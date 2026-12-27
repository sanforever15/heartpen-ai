package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type StoryFinal struct {
	Chapter   string       `json:"chapter"`
	Version   int          `json:"version"`
	Operation string       `json:"operation"`
	Facts     []StoryEntry `json:"facts"`
}

func (a *App) FinalizeChapter(p string, req StoryFinal) (Chapter, error) {
	var ch Chapter
	db, err := a.project(p)
	if err != nil {
		return ch, err
	}
	tx, err := db.Begin()
	if err != nil {
		return ch, err
	}
	defer tx.Rollback()
	if req.Operation == "" {
		return ch, errors.New("缺少定稿操作编号")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return ch, err
	}
	var previous, result, raw string
	err = tx.QueryRow("SELECT request,result FROM story_receipts WHERE operation=?", req.Operation).Scan(&previous, &result)
	if err == nil {
		if previous != string(payload) {
			return ch, errors.New("请重新确认定稿")
		}
		err = json.Unmarshal([]byte(result), &ch)
		return ch, err
	}
	if err != sql.ErrNoRows {
		return ch, err
	}
	if err = tx.QueryRow("SELECT blocks_json FROM drafts WHERE chapter_id=?", req.Chapter).Scan(&raw); err != nil {
		return ch, err
	}
	if err = json.Unmarshal([]byte(raw), &ch.Blocks); err != nil {
		return ch, err
	}
	ch, err = saveTx(tx, req.Chapter, req.Version, ch.Blocks, newID(), "定稿")
	if err != nil {
		return ch, err
	}
	if _, err = tx.Exec(`UPDATE story_entries SET stale=1 WHERE chapter=? AND json_extract(body,'$.kind')='事实'`, req.Chapter); err != nil {
		return ch, err
	}
	for _, fact := range req.Facts {
		entry := StoryEntry{Name: fact.Name, Kind: "事实", Block: fact.Block, From: req.Chapter, Read: fact.Read, Known: fact.Known, Revision: ch.RevisionID}
		if err = writeStory(tx, &entry); err != nil {
			return ch, err
		}
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO story_finals VALUES(?,?,0)", ch.ID, ch.RevisionID); err != nil {
		return ch, err
	}
	if _, err = tx.Exec("UPDATE summaries SET stale=1 WHERE chapter=?", ch.ID); err != nil {
		return ch, err
	}
	if _, err = tx.Exec("INSERT INTO story_jobs VALUES(?,'待重建')", ch.RevisionID); err != nil {
		return ch, err
	}
	if err = rebuildStory(tx, ch.ID, ch.RevisionID, ch.Blocks); err != nil {
		return ch, err
	}
	body, err := json.Marshal(ch)
	if err != nil {
		return ch, err
	}
	if _, err = tx.Exec("INSERT INTO story_receipts VALUES(?,?,?)", req.Operation, string(payload), string(body)); err != nil {
		return ch, err
	}
	return ch, tx.Commit()
}

type StorySummary struct {
	Chapter  string `json:"chapter"`
	Observer string `json:"observer"`
	Revision string `json:"revision"`
	Current  string `json:"current"`
	Text     string `json:"text"`
	Locked   bool   `json:"locked"`
	Stale    bool   `json:"stale"`
	Updated  string `json:"updated"`
}

func (a *App) GetSummary(p, c, who string) (StorySummary, error) {
	s := StorySummary{Chapter: c, Observer: who}
	db, err := a.project(p)
	if err != nil {
		return s, err
	}
	err = db.QueryRow(`SELECT coalesce(s.revision,''),coalesce(s.body,''),coalesce(s.locked,0),coalesce(s.stale,0),coalesce(s.updated,''),
 CASE WHEN f.stale=0 THEN f.revision ELSE '' END FROM story_finals f LEFT JOIN summaries s ON f.chapter=s.chapter AND s.observer=? WHERE f.chapter=?`, who, c).Scan(&s.Revision, &s.Text, &s.Locked, &s.Stale, &s.Updated, &s.Current)
	if err == sql.ErrNoRows {
		return s, nil
	}
	if s.Stale && who != "作者" {
		s.Text = ""
	}
	return s, err
}
func (a *App) SaveSummary(p string, s StorySummary) error {
	db, err := a.project(p)
	if err != nil {
		return err
	}
	if strings.TrimSpace(s.Text) == "" || len(s.Text) > 100000 || s.Observer == "" {
		return errors.New("请选择可见范围并填写摘要")
	}
	result, err := db.Exec(`INSERT OR REPLACE INTO summaries(chapter,observer,revision,body,locked)
 SELECT chapter,?,revision,?,? FROM story_finals WHERE chapter=? AND revision=? AND stale=0`, s.Observer, s.Text, s.Locked, s.Chapter, s.Revision)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return errors.New("本章尚未定稿或定稿已变更")
	}
	return nil
}
func rebuildStory(tx *sql.Tx, c, revision string, blocks []Block) error {
	// ponytail: 离线重建仅摘取章首 240 字，语义摘要需另外授权模型。
	var text []rune
	for _, b := range blocks {
		text = append(text, []rune(strings.TrimSpace(b.Text))...)
		if len(text) >= 240 {
			text = text[:240]
			break
		}
	}
	_, err := tx.Exec(`INSERT INTO summaries(chapter,observer,revision,body,locked) VALUES(?,'作者',?,?,0)
 ON CONFLICT(chapter,observer) DO UPDATE SET revision=excluded.revision,body=excluded.body,stale=0,updated=CURRENT_TIMESTAMP WHERE locked=0`, c, revision, string(text))
	if err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE story_jobs SET state='已完成' WHERE revision=?", revision)
	return err
}
func (a *App) RebuildSummary(p, c string) error {
	db, err := a.project(p)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var rev, raw string
	err = tx.QueryRow("SELECT f.revision,r.blocks_json FROM story_finals f JOIN revisions r ON r.id=f.revision WHERE f.chapter=? AND f.stale=0", c).Scan(&rev, &raw)
	if err != nil {
		return errors.New("请先定稿")
	}
	var blocks []Block
	if err = json.Unmarshal([]byte(raw), &blocks); err != nil {
		return err
	}
	if err = rebuildStory(tx, c, rev, blocks); err != nil {
		return err
	}
	return tx.Commit()
}
func (a *App) storyContext(p, c, who string) (string, error) {
	db, err := a.project(p)
	if err != nil {
		return "", err
	}
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	entries, err := storySnapshot(tx, c, who)
	if err != nil {
		return "", err
	}
	var text strings.Builder
	names := map[string]string{}
	for _, e := range entries {
		if e.Status == "已确认" && !e.Stale && e.Kind != "地图" {
			names[e.ID] = e.Name
		}
	}
	for _, e := range entries {
		if names[e.ID] == "" {
			continue
		}
		if e.Left != "" && (names[e.Left] == "" || names[e.Right] == "") {
			continue
		}
		fmt.Fprintf(&text, "%s：%s %s %s %s %s %s %s\n", e.Kind, names[e.Left], e.Name, names[e.Right], e.Alias, e.Detail, e.Phase, e.Except)
	}
	rows, err := tx.Query(`SELECT m.body FROM summaries m JOIN sections s ON s.id=m.chapter JOIN story_finals f ON f.chapter=m.chapter AND f.revision=m.revision
 WHERE m.stale=0 AND f.stale=0 AND m.observer=? AND s.sort_key<=(SELECT sort_key FROM sections WHERE id=?) ORDER BY m.locked DESC,s.sort_key DESC LIMIT 5`, who, c)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var body string
		if err = rows.Scan(&body); err != nil {
			return "", err
		}
		if body != "" {
			fmt.Fprintf(&text, "前情：%s\n", body)
		}
	}
	return text.String(), rows.Err()
}

type StoryEvidence struct {
	Chapter  string `json:"chapter"`
	Revision string `json:"revision"`
	Block    string `json:"block"`
	Text     string `json:"text"`
	Stale    bool   `json:"stale"`
}

func (a *App) GetEvidence(p, c, who, id string) (StoryEvidence, error) {
	var evidence StoryEvidence
	db, err := a.project(p)
	if err != nil {
		return evidence, err
	}
	tx, err := db.Begin()
	if err != nil {
		return evidence, err
	}
	defer tx.Rollback()
	list, err := storySnapshot(tx, c, who)
	if err != nil {
		return evidence, err
	}
	entry, err := storyFind(list, id)
	if err != nil {
		return evidence, err
	}
	// 单段原文可含其他未披露的秘密。受限视角只读已确认的事实摘录。
	if who != "作者" {
		evidence.Text = entry.Name
		return evidence, nil
	}
	if entry.Revision == "" {
		return evidence, errors.New("此记录尚未关联原文")
	}
	var raw string
	if err = tx.QueryRow("SELECT chapter_id,blocks_json FROM revisions WHERE id=?", entry.Revision).Scan(&evidence.Chapter, &raw); err != nil {
		return evidence, err
	}
	var blocks []Block
	if err = json.Unmarshal([]byte(raw), &blocks); err != nil {
		return evidence, err
	}
	evidence.Block, evidence.Revision, evidence.Stale = entry.Block, entry.Revision, entry.Stale
	for _, b := range blocks {
		if b.ID == entry.Block {
			evidence.Text = b.Text
			return evidence, nil
		}
	}
	return evidence, errors.New("找不到来源段落，请重新绑定")
}

type StoryIssue struct {
	Entry  string `json:"entry"`
	Block  string `json:"block"`
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

var journeyTime = regexp.MustCompile(`([0-9]+|[一二两三四五六七八九十])(刻钟|分钟|小时)`)

func (a *App) ReviewMemory(p, c, who string) ([]StoryIssue, error) {
	issues := []StoryIssue{}
	list, err := a.storyList(p, c, who)
	if err != nil {
		return nil, err
	}
	for _, e := range list {
		if e.Stale {
			issues = append(issues, StoryIssue{Entry: e.ID, Reason: e.Name + " · 来源已改写，需重新绑定"})
		}
	}
	if who != "作者" {
		return issues, nil
	}
	ch, err := a.readChapter(p, c)
	if err != nil {
		return nil, err
	}
	db, err := a.project(p)
	if err != nil {
		return nil, err
	}
	order, err := storyOrder(db)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, e := range list {
		if !e.Stale && e.Status == "已确认" {
			names[e.ID] = e.Name
		}
	}
	rows, err := db.Query(`SELECT body FROM story_entries WHERE json_extract(body,'$.name')='习得' AND stale=0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var e StoryEntry
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &e); err != nil {
			return nil, err
		}
		if order[e.From] > order[c] && names[e.ID] == "" {
			list = append(list, e)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for _, e := range list {
		if e.Status != "已确认" || e.Stale || names[e.Left] == "" || names[e.Right] == "" {
			continue
		}
		for _, b := range ch.Blocks {
			if !strings.Contains(b.Text, names[e.Left]) || !strings.Contains(b.Text, names[e.Right]) || e.Except != "" && strings.Contains(b.Text, e.Except) {
				continue
			}
			reason := ""
			if e.Name == "习得" && order[e.From] > order[c] {
				reason = fmt.Sprintf("%s 到第 %d 章才习得 %s，请核实是否提前使用", names[e.Left], order[e.From], names[e.Right])
			}
			if e.Kind == "路线" && e.Minutes > 0 {
				if m := journeyTime.FindStringSubmatch(b.Text); len(m) > 0 {
					n, err := strconv.Atoi(m[1])
					if err != nil {
						n = map[string]int{"一": 1, "二": 2, "两": 2, "三": 3, "四": 4, "五": 5, "六": 6, "七": 7, "八": 8, "九": 9, "十": 10}[m[1]]
					}
					minutes := e.Minutes
					if strings.Contains(b.Text, "往返") {
						minutes *= 2
					}
					if n*map[string]int{"刻钟": 15, "分钟": 1, "小时": 60}[m[2]] < minutes {
						reason = fmt.Sprintf("%s 至 %s · %s 需 %d 分钟，原文为%s，请核实交通方式", names[e.Left], names[e.Right], e.Name, minutes, m[0])
					}
				}
			}
			if reason != "" {
				issues = append(issues, StoryIssue{Entry: e.ID, Block: b.ID, Text: b.Text, Reason: reason})
			}
		}
	}
	return issues, nil
}
