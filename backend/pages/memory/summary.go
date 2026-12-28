package memory

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"heartpen-ai/internal/store"
)

type Memory struct {
	Store *store.State
}

type StorySummary struct {
	Snapshot      string         `json:"snapshot"`
	ConfirmLocked bool           `json:"confirmLocked"`
	Pending       []StoryPending `json:"pending,omitempty"`
	RunID         string         `json:"runId"`
	Chapter       string         `json:"chapter"`
	Observer      string         `json:"observer"`
	Revision      string         `json:"revision"`
	Current       string         `json:"current"`
	Text          string         `json:"text"`
	Locked        bool           `json:"locked"`
	Stale         bool           `json:"stale"`
	Updated       string         `json:"updated"`
}

type StoryPending struct {
	Chapter string `json:"chapter"`
	State   string `json:"state"`
}

func summaryRow(db store.StoryReader, p, c, who string) (StorySummary, error) {
	s := StorySummary{Chapter: c, Observer: who}
	err := db.QueryRow(`SELECT coalesce(s.revision,''),coalesce(s.body,''),coalesce(s.locked,0),coalesce(s.stale,0),coalesce(s.updated,''),
 CASE WHEN f.stale=0 THEN f.revision ELSE '' END FROM story_finals f LEFT JOIN summaries s ON f.chapter=s.chapter AND s.observer=? WHERE f.chapter=?`, who, c).Scan(&s.Revision, &s.Text, &s.Locked, &s.Stale, &s.Updated, &s.Current)
	if err == sql.ErrNoRows {
		return s, nil
	}
	// 同一秒内可多次修改同一定稿的摘要，时间戳不足以判断冲突。
	if s.Revision != "" {
		key := fmt.Sprintf("%q %q %q %q %q %q %t %t %q", p, c, who, s.Revision, s.Current, s.Text, s.Locked, s.Stale, s.Updated)
		s.Snapshot = fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
	}
	return s, err
}

func (a *Memory) GetSummary(p, c, who string) (StorySummary, error) {
	db, err := a.Store.Project(p)
	if err != nil {
		return StorySummary{}, err
	}
	if who != "作者" && who != "读者" {
		if _, err = store.StorySnapshot(db, c, who); err != nil {
			return StorySummary{}, err
		}
	}
	s, err := summaryRow(db, p, c, who)
	if err != nil {
		return s, err
	}
	if who != "作者" {
		if s.Stale {
			s.Text = ""
		}
		return s, nil
	}
	rows, err := db.Query(`SELECT m.chapter,CASE WHEN f.stale THEN '待定稿' WHEN m.locked THEN '待核对' ELSE '待重建' END
 FROM summaries m JOIN story_finals f ON f.chapter=m.chapter JOIN sections s ON s.id=m.chapter
 WHERE m.stale AND m.observer='作者' ORDER BY s.sort_key`)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var job StoryPending
		if err = rows.Scan(&job.Chapter, &job.State); err != nil {
			return s, err
		}
		s.Pending = append(s.Pending, job)
	}
	return s, rows.Err()
}

// 同一视角的后章可能引用此前摘要。只标记过期，保留锁定文本供作者核对。
func invalidateFollowing(tx *sql.Tx, chapter, observer, text string, rebuilding bool) error {
	_, err := tx.Exec(`UPDATE summaries SET stale=1 WHERE observer=?1 AND stale=0
 AND chapter IN (SELECT id FROM sections WHERE sort_key>(SELECT sort_key FROM sections WHERE id=?2))
 AND NOT EXISTS (SELECT 1 FROM summaries WHERE observer=?1 AND chapter=?2
 AND ((stale=0 AND body=?3) OR (?4 AND locked=1)))`, observer, chapter, text, rebuilding)
	return err
}

func (a *Memory) SaveSummary(p string, s StorySummary) error {
	db, err := a.Store.Project(p)
	if err != nil {
		return err
	}
	if strings.TrimSpace(s.Text) == "" || len(s.Text) > 100000 || s.Observer == "" {
		return errors.New("请选择可见范围并填写摘要")
	}
	tx, err := store.BeginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if s.Observer != "作者" && s.Observer != "读者" {
		if _, err := store.StorySnapshot(tx, s.Chapter, s.Observer); err != nil {
			return err
		}
	}
	current, err := summaryRow(tx, p, s.Chapter, s.Observer)
	if err != nil {
		return err
	}
	if current.Snapshot != s.Snapshot {
		return errors.New("REV_CONFLICT 目标摘要已变化，请重新核对后保存")
	}
	if current.Locked && !s.ConfirmLocked {
		return errors.New("目标摘要已锁定，请先确认是否覆盖")
	}
	if s.RunID != "" {
		if s.Observer != "作者" {
			return errors.New("模型摘要仅供作者审阅，请另行编写受限视角版本")
		}
		list, err := storyCandidates(tx, p, s.Chapter, "前情摘要", s.RunID)
		if err != nil {
			return err
		}
		if len(list) != 1 {
			return errors.New("摘要候选已过期或未完成，请重新生成")
		}
	}
	if err = invalidateFollowing(tx, s.Chapter, s.Observer, s.Text, false); err != nil {
		return err
	}
	result, err := tx.Exec(`INSERT OR REPLACE INTO summaries(chapter,observer,revision,body,locked)
 SELECT chapter,?,revision,?,? FROM story_finals WHERE chapter=? AND revision=? AND stale=0`, s.Observer, s.Text, s.Locked, s.Chapter, s.Revision)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return errors.New("本章尚未定稿或定稿已变更")
	}
	if s.Observer == "作者" {
		if _, err = tx.Exec("UPDATE story_jobs SET state='已完成' WHERE revision=?", s.Revision); err != nil {
			return err
		}
	}
	return store.CommitEdit(tx)
}

func rebuildStory(tx *sql.Tx, c, revision string, blocks []store.Block) error {
	// 离线摘录覆盖开头、转折和结尾，保留原句顺序。
	parts := []string{}
	for _, b := range blocks {
		if s := strings.TrimSpace(b.Text); s != "" {
			parts = append(parts, s)
		}
	}
	text := strings.Join(parts, "\n")
	if runes := []rune(text); len(runes) > 300 {
		if len(parts) < 3 {
			text = string(runes[:135]) + "……" + string(runes[len(runes)-135:])
		} else {
			var excerpts []string
			n := min(5, len(parts))
			for i := 0; i < n; i++ {
				part := []rune(parts[i*(len(parts)-1)/(n-1)])
				budget := 280 / n
				if len(part) > budget {
					if i == n-1 {
						part = part[len(part)-budget:]
					} else {
						part = part[:budget]
					}
				}
				excerpts = append(excerpts, string(part))
			}
			text = strings.Join(excerpts, "……\n")
		}
	}
	if err := invalidateFollowing(tx, c, "作者", text, true); err != nil {
		return err
	}
	result, err := tx.Exec(`INSERT OR REPLACE INTO summaries(chapter,observer,revision,body,locked)
 SELECT ?,'作者',?,?,0 WHERE NOT EXISTS(SELECT 1 FROM summaries WHERE chapter=? AND observer='作者' AND locked=1)`, c, revision, text, c)
	if err != nil {
		return err
	}
	state := "已完成"
	if n, _ := result.RowsAffected(); n == 0 {
		state = "待核对"
	}
	_, err = tx.Exec("UPDATE story_jobs SET state=? WHERE revision=?", state, revision)
	return err
}

func (a *Memory) RebuildSummary(p, c, snapshot string) error {
	db, err := a.Store.Project(p)
	if err != nil {
		return err
	}
	tx, err := store.BeginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := summaryRow(tx, p, c, "作者")
	if err != nil {
		return err
	}
	if current.Snapshot != snapshot {
		return errors.New("REV_CONFLICT 目标摘要已变化，请重新核对后重建")
	}
	var rev, raw string
	err = tx.QueryRow("SELECT f.revision,r.blocks_json FROM story_finals f JOIN revisions r ON r.id=f.revision WHERE f.chapter=? AND f.stale=0", c).Scan(&rev, &raw)
	if err != nil {
		return errors.New("请先定稿")
	}
	blocks, err := store.DecodeBlocks(raw, nil)
	if err != nil {
		return err
	}
	if err = rebuildStory(tx, c, rev, blocks); err != nil {
		return err
	}
	return store.CommitEdit(tx)
}
