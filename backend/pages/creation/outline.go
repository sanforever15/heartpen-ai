package creation

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/models"
)

func insertSection(tx *sql.Tx, s Section, blocks []store.Block) error {
	body, n, e := store.EncodeBlocks(blocks)
	if e != nil {
		return e
	}
	_, e = tx.Exec("INSERT INTO sections VALUES(?,?,(SELECT coalesce(max(sort_key),0)+1 FROM sections),?,?)", s.ID, s.Title, s.Volume, s.Outline)
	if e != nil {
		return e
	}
	_, e = tx.Exec("INSERT INTO drafts VALUES(?,0,?,?,?)", s.ID, body, n, store.NowText())
	return e
}

// 规划只在首次保存时建表，旧作品和只读作品无需迁移。
const PlanSchema = `CREATE TABLE IF NOT EXISTS writing_plans(
 scope TEXT PRIMARY KEY NOT NULL CHECK(scope='总纲' OR (scope GLOB '卷/?*' AND length(CAST(scope AS BLOB))<=516) OR scope GLOB '场景/?*'),
 body TEXT NOT NULL CHECK(length(CAST(body AS BLOB)) BETWEEN 1 AND 1000000))`

func HasPlans(db rowReader) (bool, error) {
	var ok bool
	err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='writing_plans')").Scan(&ok)
	return ok, err
}

func (a *Creation) ListPlans(p string) (map[string]string, error) {
	db, e := a.Store.Project(p)
	if e != nil {
		return nil, e
	}
	out := map[string]string{}
	if ok, e := HasPlans(db); e != nil || !ok {
		return out, e
	}
	rows, e := db.Query("SELECT scope,body FROM writing_plans")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if e = rows.Scan(&k, &v); e != nil {
			return nil, e
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (a *Creation) SavePlan(p, key, body string) error {
	return a.savePlan(p, key, body, nil)
}

func (a *Creation) SavePlanAt(p, key, original, body string) error {
	return a.savePlan(p, key, body, &original)
}

func (a *Creation) savePlan(p, key, body string, original *string) error {
	if len(body) > 1000000 || len(key) > 516 || strings.ContainsRune(key, 0) {
		return errors.New("规划名称或正文过长")
	}
	db, e := a.Store.Project(p)
	if e != nil {
		return e
	}
	tx, e := store.BeginEdit(db)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	volume, isVolume := strings.CutPrefix(key, "卷/")
	if key != "总纲" && !(isVolume && strings.TrimSpace(volume) != "") {
		var id string
		if e = tx.QueryRow("SELECT id FROM sections WHERE '场景/'||id=?", key).Scan(&id); e != nil {
			return errors.New("规划范围无效")
		}
	}
	if _, e = tx.Exec(PlanSchema); e != nil {
		return e
	}
	if original != nil {
		var current string
		if e = tx.QueryRow("SELECT coalesce((SELECT body FROM writing_plans WHERE scope=?),'')", key).Scan(&current); e != nil {
			return e
		}
		if current != *original {
			return errors.New("REV_CONFLICT 规划已更新，请保留编辑内容并重新打开目录核对")
		}
	}
	if strings.TrimSpace(body) == "" {
		_, e = tx.Exec("DELETE FROM writing_plans WHERE scope=?", key)
	} else {
		_, e = tx.Exec("INSERT OR REPLACE INTO writing_plans VALUES(?,?)", key, body)
	}
	if e != nil {
		return e
	}
	return store.CommitEdit(tx)
}

func (a *Creation) PreviewSplit(p, cid string) (Chapter, error) {
	return LoadChapter(a, p, cid)
}

func (a *Creation) SplitChapter(p, cid string, base, at int, title string) (Section, error) {
	var next Section
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 1024 {
		return next, errors.New("请填写新章标题")
	}
	db, e := a.Store.Project(p)
	if e != nil {
		return next, e
	}
	tx, e := store.BeginEdit(db)
	if e != nil {
		return next, e
	}
	defer tx.Rollback()
	c, e := ChapterRow(tx, cid)
	if e != nil {
		return next, e
	}
	if c.Version != base || at < 1 || at >= len(c.Blocks) {
		return next, errors.New("拆分位置或正文已变化，请重新预览")
	}
	next = Section{ID: store.NewID(), Title: title, Volume: c.Volume}
	if _, e = SaveTx(tx, cid, base, c.Blocks[:at], store.NewID(), "拆章"); e != nil {
		return next, e
	}
	if e = insertSection(tx, next, c.Blocks[at:]); e != nil {
		return next, e
	}
	var pos int
	if e = tx.QueryRow("SELECT sort_key+1 FROM sections WHERE id=?", cid).Scan(&pos); e != nil {
		return next, e
	}
	if _, e = tx.Exec("UPDATE sections SET sort_key=CASE WHEN id=? THEN ? ELSE sort_key+1 END WHERE sort_key>=?", next.ID, pos, pos); e != nil {
		return next, e
	}
	return next, tx.Commit()
}

func validateSection(s Section) (Section, error) {
	// 目录是卷名的层级路径，章节 ID 与正文独立于路径，旧版仍能打开。
	if s.Volume != "" {
		parts := strings.Split(s.Volume, "/")
		for i, v := range parts {
			v = strings.TrimSpace(v)
			if v == "" || v == "." || v == ".." || strings.ContainsAny(v, "\n\r\x00") {
				return s, errors.New("目录各层名称不能为空或为相对路径")
			}
			parts[i] = v
		}
		s.Volume = strings.Join(parts, "/")
	}
	if strings.TrimSpace(s.Title) == "" || len(s.Title) > 1024 || len(s.Volume) > 512 || len(s.Outline) > 1000000 {
		return s, errors.New("请检查章名与大纲长度")
	}
	return s, nil
}

type OutlineDraft struct {
	Summary  string         `json:"summary"`
	Volume   string         `json:"volume"`
	Chapters []Section      `json:"chapters"`
	ClueDue  map[string]int `json:"clueDue,omitempty"`
}

func CluePlanKey(e store.StoryEntry) string {
	if e.Kind != "伏笔" || e.Status != "已确认" || e.Stale || e.Due == "" || e.To != "" || e.Phase == "回收" || e.Phase == "放弃" {
		return ""
	}
	raw, _ := json.Marshal(e)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// 总纲只追加，章节统一建在书末。任何一章无效都由采纳事务回滚。
func AppendOutline(tx *sql.Tx, d OutlineDraft) error {
	summary := strings.TrimSpace(d.Summary)
	if len(d.Chapters) > 30 || len(d.Chapters) == 0 && summary == "" || len(summary) > 1000000 {
		return errors.New("请填写总纲或选择一至三十章")
	}
	if summary != "" {
		if !models.HasVisibleText(summary) {
			return errors.New("总纲缺少可见文字")
		}
		if _, err := tx.Exec(PlanSchema); err != nil {
			return err
		}
		var old string
		if err := tx.QueryRow("SELECT coalesce((SELECT body FROM writing_plans WHERE scope='总纲'),'')").Scan(&old); err != nil {
			return err
		}
		if old != "" {
			summary = old + "\n" + summary
		}
		if len(summary) > 1000000 {
			return errors.New("追加后总纲过长")
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO writing_plans VALUES('总纲',?)", summary); err != nil {
			return err
		}
	}
	ids := make([]string, len(d.Chapters))
	for i, ch := range d.Chapters {
		s, err := validateSection(Section{ID: store.NewID(), Title: strings.TrimSpace(ch.Title), Volume: d.Volume, Outline: strings.TrimSpace(ch.Outline)})
		if err != nil {
			return err
		}
		if !models.HasVisibleText(s.Title) || !models.HasVisibleText(s.Outline) || strings.ContainsAny(s.Title, "\n\r\x00") {
			return errors.New("每章都需要单行章名和有效章纲")
		}
		if err = insertSection(tx, s, []store.Block{{ID: store.NewID(), Text: ""}}); err != nil {
			return err
		}
		ids[i] = s.ID
	}
	if len(d.ClueDue) == 0 {
		return nil
	}
	for _, n := range d.ClueDue {
		if n < 1 || n > len(ids) {
			return errors.New("请为伏笔选择已勾选的新章节")
		}
	}
	entries, err := store.StorySnapshot(tx, ids[0], "作者")
	if err != nil {
		return err
	}
	updated := 0
	for _, e := range entries {
		key := CluePlanKey(e)
		n := d.ClueDue[key]
		if key == "" || n == 0 {
			continue
		}
		// 只改最新版本的预期回收章，保留进度、原始参与人和证据。
		var id string
		if err = tx.QueryRow("UPDATE story_entries SET body=json_set(body,'$.due',?) WHERE id=? AND chapter=? RETURNING id", ids[n-1], e.ID, e.From).Scan(&id); err != nil {
			return err
		}
		updated++
	}
	if updated != len(d.ClueDue) {
		return errors.New("伏笔已变化，请重新检查章纲并安排回收章节")
	}
	return nil
}

func (a *Creation) SaveSection(id string, s Section) (Section, error) {
	s, e := validateSection(s)
	if e != nil {
		return s, e
	}
	db, e := a.Store.Project(id)
	if e != nil {
		return s, e
	}
	tx, e := store.BeginEdit(db)
	if e != nil {
		return s, e
	}
	defer tx.Rollback()
	if s.ID == "" {
		s.ID = store.NewID()
		e = insertSection(tx, s, []store.Block{{ID: store.NewID(), Text: ""}})
		if e == nil && s.Before != "" {
			var pos int
			if e = tx.QueryRow("SELECT sort_key FROM sections WHERE id=?", s.Before).Scan(&pos); e != nil {
				return s, errors.New("插入位置已变化")
			}
			_, e = tx.Exec("UPDATE sections SET sort_key=CASE WHEN id=? THEN ? ELSE sort_key+1 END WHERE sort_key>=?", s.ID, pos, pos)
			s.Before = ""
		}
	} else {
		e = tx.QueryRow("UPDATE sections SET title=?,volume=?,outline=? WHERE id=? RETURNING id", s.Title, s.Volume, s.Outline, s.ID).Scan(&s.ID)
	}
	if e != nil {
		return s, e
	}
	return s, store.CommitEdit(tx)
}

func (a *Creation) ListSections(id string) ([]Section, error) {
	db, e := a.Store.Project(id)
	if e != nil {
		return nil, e
	}
	tx, e := db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = CheckChapters(tx); e != nil {
		return nil, e
	}
	rows, e := tx.Query(`SELECT id,title,volume,outline,words,
	 CASE WHEN f.stale=0 THEN '已定稿' WHEN f.stale=1 THEN '待重新定稿'
	 WHEN words>0 THEN '写作中' ELSE '未动笔' END
	 FROM sections JOIN drafts ON id=chapter_id LEFT JOIN story_finals f ON f.chapter=id ORDER BY sort_key`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []Section{}
	for rows.Next() {
		var s Section
		if e = rows.Scan(&s.ID, &s.Title, &s.Volume, &s.Outline, &s.Words, &s.Progress); e != nil {
			return nil, e
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (a *Creation) MoveSection(id, cid string, direction int) ([]Section, error) {
	if direction != 1 && direction != -1 {
		return nil, errors.New("方向无效")
	}
	db, e := a.Store.Project(id)
	if e != nil {
		return nil, e
	}
	tx, e := store.BeginEdit(db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRow("SELECT sort_key FROM sections WHERE id=?", cid).Scan(&n); e != nil {
		return nil, e
	}
	prior, e := store.StoryIssues(tx)
	if e != nil {
		return nil, e
	}
	r, e := tx.Exec("UPDATE sections SET sort_key=CASE sort_key WHEN ? THEN ? ELSE ? END WHERE sort_key IN (?,?)", n, n+direction, n, n, n+direction)
	if e != nil {
		return nil, e
	}
	if count, _ := r.RowsAffected(); count != 2 {
		return nil, errors.New("已经在目录边界")
	}
	if e = store.CheckStoryChanges(tx, prior); e != nil {
		return nil, e
	}
	if e = store.CommitEdit(tx); e != nil {
		return nil, e
	}
	return a.ListSections(id)
}
