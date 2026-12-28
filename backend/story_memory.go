package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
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
	tx, err := beginEdit(db)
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
	var previous, result string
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
	if ch, err = chapterRow(tx, req.Chapter); err != nil {
		return ch, err
	}
	ch, err = saveTx(tx, req.Chapter, req.Version, ch.Blocks, newID(), "定稿")
	if err != nil {
		return ch, err
	}
	// 后章补充说明仍可能引用本章的旧定稿。
	if _, err = tx.Exec(`UPDATE story_entries SET stale=1 WHERE body->>'kind'='事实' AND
		(chapter=? OR revision IN (SELECT revision FROM story_finals WHERE chapter=?))`, req.Chapter, req.Chapter); err != nil {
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
	if err = invalidateSummaries(tx, ch.ID); err != nil {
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
	Pending  []StoryPending `json:"pending,omitempty"`
	RunID    string         `json:"runId"`
	Chapter  string         `json:"chapter"`
	Observer string         `json:"observer"`
	Revision string         `json:"revision"`
	Current  string         `json:"current"`
	Text     string         `json:"text"`
	Locked   bool           `json:"locked"`
	Stale    bool           `json:"stale"`
	Updated  string         `json:"updated"`
}

type StoryPending struct {
	Chapter string `json:"chapter"`
	State   string `json:"state"`
}

type StoryCandidate struct {
	Evidence    []StoryEvidence `json:"evidence"`
	ID          string          `json:"id"`
	Text        string          `json:"text"`
	Stamp       string          `json:"stamp"`
	Destination string          `json:"destination"`
}

var storyQuote = regexp.MustCompile(`第\s*([0-9]+)\s*段[ ：:]*[「“]([^」”\n]+)[」”]`)

// 列表与采纳复用同一条查询，版本变动、取消与未完成的回复不能成为依据。
func storyCandidates(db storyReader, p, c, task, id string) ([]StoryCandidate, error) {
	entries, err := storySnapshot(db, c, "作者")
	if err != nil {
		return nil, err
	}
	prior, err := snapshotText(db, c, "作者", false, entries)
	if err != nil {
		return nil, err
	}
	_, facts, err := relatedFacts(entries, c, "")
	if err != nil {
		return nil, err
	}
	current := contextScope(prior, facts, map[string]string{})
	legacy := contextScope(prior, facts, nil)
	rows, err := db.Query(`SELECT r.id,json_extract(r.data,'$.text'),coalesce(json_extract(r.data,'$.stamp'),''),coalesce(json_extract(r.data,'$.destination'),'')
 FROM ai_runs r JOIN drafts d ON d.chapter_id=r.chapter
 LEFT JOIN story_finals f ON f.chapter=r.chapter AND f.stale=0
 WHERE r.chapter=? AND json_extract(r.data,'$.request.projectId')=? AND json_extract(r.data,'$.request.chapterId')=r.chapter
 AND json_extract(r.data,'$.id')=r.id AND json_extract(r.data,'$.request.version')=d.version
 AND json_extract(r.data,'$.request.observer')='作者' AND json_extract(r.data,'$.status')='completed'
 AND json_extract(r.data,'$.request.task')=? AND (?='一致性检查' OR f.revision IS NOT NULL)
 AND json_extract(r.data,'$.scope') IN (?,?)
 AND trim(json_extract(r.data,'$.text'))<>'' AND (?='' OR r.id=?) ORDER BY r.rowid DESC LIMIT 20`, c, p, task, task, current, legacy, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []StoryCandidate{}
	for rows.Next() {
		var v StoryCandidate
		if err = rows.Scan(&v.ID, &v.Text, &v.Stamp, &v.Destination); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func (a *App) StoryCandidates(p, c, who, task string) ([]StoryCandidate, error) {
	if who != "作者" || task != "前情摘要" && task != "一致性检查" {
		return nil, errors.New("请在作者视角查看本章记忆候选")
	}
	db, err := a.runDB(p)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	list, err := storyCandidates(tx, p, c, task, "")
	if err != nil || len(list) == 0 {
		return list, err
	}
	ch, err := chapterRow(tx, c)
	if err != nil {
		return nil, err
	}
	for i, r := range list {
		for _, m := range storyQuote.FindAllStringSubmatch(r.Text, 100) {
			n, err := strconv.Atoi(m[1])
			if err == nil && n > 0 && n <= len(ch.Blocks) && strings.TrimSpace(m[2]) != "" && strings.Contains(ch.Blocks[n-1].Text, m[2]) {
				list[i].Evidence = append(list[i].Evidence, StoryEvidence{Chapter: c, Block: ch.Blocks[n-1].ID, Text: m[2]})
			}
		}
	}
	return list, nil
}

func (a *App) GetSummary(p, c, who string) (StorySummary, error) {
	s := StorySummary{Chapter: c, Observer: who}
	db, err := a.project(p)
	if err != nil {
		return s, err
	}
	err = db.QueryRow(`SELECT coalesce(s.revision,''),coalesce(s.body,''),coalesce(s.locked,0),coalesce(s.stale,0),coalesce(s.updated,''),
 CASE WHEN f.stale=0 THEN f.revision ELSE '' END FROM story_finals f LEFT JOIN summaries s ON f.chapter=s.chapter AND s.observer=? WHERE f.chapter=?`, who, c).Scan(&s.Revision, &s.Text, &s.Locked, &s.Stale, &s.Updated, &s.Current)
	if err != nil && err != sql.ErrNoRows {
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
func (a *App) SaveSummary(p string, s StorySummary) error {
	db, err := a.project(p)
	if err != nil {
		return err
	}
	if strings.TrimSpace(s.Text) == "" || len(s.Text) > 100000 || s.Observer == "" {
		return errors.New("请选择可见范围并填写摘要")
	}
	tx, err := beginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if s.Observer != "作者" && s.Observer != "读者" {
		entries, err := storySnapshot(tx, s.Chapter, "作者")
		if err != nil {
			return err
		}
		if person, err := storyFind(entries, s.Observer); err != nil || person.Kind != "人物" {
			return errors.New("本章没有该人物，请重新选择摘要视角")
		}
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
	return tx.Commit()
}
func rebuildStory(tx *sql.Tx, c, revision string, blocks []Block) error {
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
func (a *App) RebuildSummary(p, c string) error {
	db, err := a.project(p)
	if err != nil {
		return err
	}
	tx, err := beginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var rev, raw string
	err = tx.QueryRow("SELECT f.revision,r.blocks_json FROM story_finals f JOIN revisions r ON r.id=f.revision WHERE f.chapter=? AND f.stale=0", c).Scan(&rev, &raw)
	if err != nil {
		return errors.New("请先定稿")
	}
	blocks, err := decodeBlocks(raw, nil)
	if err != nil {
		return err
	}
	if err = rebuildStory(tx, c, rev, blocks); err != nil {
		return err
	}
	return tx.Commit()
}
func (a *App) FindFacts(p, c, who, q string) ([]StoryEntry, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 512 {
		return nil, errors.New("请输入不超过 512 字节的检索词")
	}
	visible, err := a.storyList(p, c, who, "事实")
	if err != nil {
		return nil, err
	}
	return rankFacts(visible, q), nil
}

func rankFacts(visible []StoryEntry, q string) []StoryEntry {
	byID := map[string]StoryEntry{}
	var notes []LibraryNote
	for _, fact := range visible {
		if fact.Stale || fact.Status != "已确认" {
			continue
		}
		byID[fact.ID] = fact
		notes = append(notes, LibraryNote{ID: fact.ID, Title: fact.Name, Body: fact.Detail})
	}
	results := []StoryEntry{}
	for _, n := range rankNotes(notes, q) {
		results = append(results, byID[n.ID])
		if len(results) == 5 {
			break
		}
	}
	return results
}

func (a *App) longMemory(p, c, who, query string) (string, string, error) {
	db, err := a.project(p)
	if err != nil {
		return "", "", err
	}
	facts, err := storySnapshot(db, c, who)
	if err != nil {
		return "", "", err
	}
	return relatedFacts(facts, c, query)
}
func relatedFacts(facts []StoryEntry, c, query string) (string, string, error) {
	facts = slices.DeleteFunc(facts, func(e StoryEntry) bool {
		return e.Kind != "事实" || e.From == c || e.Stale || e.Status != "已确认"
	})
	scope, err := json.Marshal(facts)
	query = strings.TrimSpace(query)
	if err != nil || query == "" {
		return "", string(scope), err
	}
	var text strings.Builder
	for _, fact := range rankFacts(facts, query) {
		fmt.Fprintf(&text, "已确认事实（章节 %s）：%s %s\n", fact.From, fact.Name, fact.Detail)
	}
	return text.String(), string(scope), nil
}

func (a *App) storyContext(p, c, who string) (string, error) {
	return a.storyText(p, c, who, true)
}
func (a *App) priorStoryContext(p, c, who string) (string, error) {
	return a.storyText(p, c, who, false)
}
func (a *App) storyText(p, c, who string, includeCurrent bool) (string, error) {
	text, _, err := a.contextSnapshot(p, c, who, includeCurrent, "")
	return text, err
}

// 设定与相关事实复用同一份可见快照，避免重复读图和混用修订。
func (a *App) contextSnapshot(p, c, who string, includeCurrent bool, recall string) (string, []StoryEntry, error) {
	db, err := a.project(p)
	if err != nil {
		return "", nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	entries, err := storySnapshot(tx, c, who)
	if err != nil {
		return "", nil, err
	}
	text, err := snapshotText(tx, c, who, includeCurrent, entries)
	if err == nil && recall != "" && who == "作者" {
		// ponytail: 先扫描定稿，检索耗时超标后再增加按修订维护的全文索引。
		rows, e := tx.Query(`SELECT s.sort_key,b.key+1,substr(b.value->>'text',max(1,instr(b.value->>'text',?)-80),224)
		FROM sections s JOIN story_finals f ON f.chapter=s.id AND f.stale=0
		JOIN revisions r ON r.id=f.revision AND r.chapter_id=s.id, json_each(r.blocks_json) b
		WHERE s.sort_key<(SELECT sort_key FROM sections WHERE id=?) AND instr(b.value->>'text',?)>0
		ORDER BY s.sort_key DESC,b.key LIMIT 5`, recall, c, recall)
		if e != nil {
			return "", nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var chapter, paragraph int
			var excerpt string
			if e = rows.Scan(&chapter, &paragraph, &excerpt); e != nil {
				return "", nil, e
			}
			text += fmt.Sprintf("前章原文（第%d章第%d段）：%s\n", chapter, paragraph, strings.ReplaceAll(excerpt, "\n", " "))
		}
		err = rows.Err()
	}
	return text, entries, err
}
func snapshotText(tx storyReader, c, who string, includeCurrent bool, entries []StoryEntry) (string, error) {
	var text strings.Builder
	order, err := storyOrder(tx)
	if err != nil {
		return "", err
	}
	names := map[string]string{}
	for _, e := range entries {
		if e.Status == "已确认" && !e.Stale && e.Kind != "地图" {
			names[e.ID] = e.Name
		}
	}
	if issues := affiliationIssues(entries, names); len(issues) > 0 {
		return "", errors.New(issues[0].Reason + "，请先在智能记忆中核对归属")
	}
	for _, e := range entries {
		if names[e.ID] == "" || e.Kind == "事实" && e.From != c {
			continue
		}
		if e.Left != "" && (names[e.Left] == "" || names[e.Right] == "") {
			continue
		}
		info := e.Detail
		for _, person := range e.People {
			if name := names[person]; name != "" {
				info += " 参与人：" + name
			}
		}
		if who == "作者" && e.Kind == "伏笔" && e.Due != "" && (e.Phase == "埋设" || e.Phase == "推进") {
			info += fmt.Sprintf(" 计划第%d章回收", order[e.Due])
			if order[e.Due] < order[c] {
				info += "（已逾期）"
			} else if e.Due == c {
				info += "（本章到期）"
			}
		}
		if e.Kind == "路线" && e.Minutes > 0 {
			info += fmt.Sprintf(" 单程%d分钟", e.Minutes)
		}
		if e.Except != "" {
			info += " 例外条件：" + e.Except
		}
		fmt.Fprintf(&text, "%s：%s %s %s %s %s %s\n", e.Kind, names[e.Left], e.Name, names[e.Right], e.Alias, info, e.Phase)
	}
	rows, err := tx.Query(`SELECT m.body,m.locked FROM summaries m JOIN sections s ON s.id=m.chapter JOIN story_finals f ON f.chapter=m.chapter AND f.revision=m.revision
 WHERE m.stale=0 AND f.stale=0 AND m.observer=? AND s.sort_key<=(SELECT sort_key FROM sections WHERE id=?) AND (? OR s.id<>?) ORDER BY m.locked DESC,s.sort_key DESC`, who, c, includeCurrent, c)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	recent := 0
	for rows.Next() {
		var body string
		var locked bool
		if err = rows.Scan(&body, &locked); err != nil {
			return "", err
		}
		if locked {
			fmt.Fprintf(&text, "锁定摘要：%s\n", strings.ReplaceAll(body, "\n", "\n锁定摘要："))
		} else if body != "" {
			fmt.Fprintf(&text, "前情：%s\n", body)
			recent++
			if recent == 5 {
				break
			}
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
	return storyEvidence(tx, entry)
}

func storyEvidence(tx *sql.Tx, entry StoryEntry) (StoryEvidence, error) {
	var evidence StoryEvidence
	if entry.Revision == "" {
		return evidence, errors.New("此记录尚未关联原文")
	}
	var raw string
	if err := tx.QueryRow("SELECT chapter_id,blocks_json FROM revisions WHERE id=?", entry.Revision).Scan(&evidence.Chapter, &raw); err != nil {
		return evidence, err
	}
	blocks, err := decodeBlocks(raw, nil)
	if err != nil {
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
	Evidence []StoryEvidence `json:"evidence"`
	Entry    string          `json:"entry"`
	Related  []string        `json:"related"`
	Block    string          `json:"block"`
	Text     string          `json:"text"`
	Reason   string          `json:"reason"`
}

// 旧版作品可能已保存互斥归属。只在当前视角能看到的关系内核对。
func affiliationIssues(entries []StoryEntry, names map[string]string) []StoryIssue {
	var issues []StoryIssue
	parents := map[string]StoryEntry{}
	for _, e := range entries {
		if e.Kind != "关系" || e.Name != "归属" && e.Name != "隶属" || names[e.ID] == "" || names[e.Left] == "" || names[e.Right] == "" {
			continue
		}
		if first, ok := parents[e.Left]; ok {
			issues = append(issues, StoryIssue{Entry: first.ID, Related: []string{e.ID}, Reason: fmt.Sprintf("归属冲突：%s 同时归属 %s 和 %s", names[e.Left], names[first.Right], names[e.Right])})
		} else {
			parents[e.Left] = e
		}
	}
	return issues
}

func (a *App) ReviewMemory(p, c, who string) ([]StoryIssue, error) {
	issues := []StoryIssue{}
	db, err := a.project(p)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	list, err := storySnapshot(tx, c, who)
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
	ch, err := chapterRow(tx, c)
	if err != nil {
		return nil, err
	}
	order, err := storyOrder(tx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	type moment struct {
		day            int
		entry, chapter string
		block          Block
	}
	latest := map[string]moment{}
	for _, e := range list {
		if !e.Stale && e.Status == "已确认" {
			names[e.ID] = e.Name
			if e.Kind == "伏笔" && e.Due != "" && order[e.Due] < order[c] && (e.Phase == "" || e.Phase == "埋设" || e.Phase == "推进") {
				issues = append(issues, StoryIssue{Entry: e.ID, Reason: fmt.Sprintf("伏笔“%s”已逾期，原计划第 %d 章回收", e.Name, order[e.Due])})
			}
			if e.Kind == "事实" && e.From != c {
				key, day := storyDay(e.Name)
				old := latest[key]
				if day > 0 && (order[e.From] > order[old.chapter] || e.From == old.chapter && day > old.day) {
					latest[key] = moment{day: day, entry: e.ID, chapter: e.From}
				}
			}
		}
	}
	issues = append(issues, affiliationIssues(list, names)...)
	// ponytail: 只比较作者显式标注的同名事实，自由文本仍交给模型和作者核对。
	type factValue struct{ id, chapter, value string }
	prior := map[string]factValue{}
	for _, e := range list {
		if e.Kind != "事实" || names[e.ID] == "" {
			continue
		}
		key, value, ok := strings.Cut(strings.ReplaceAll(e.Name, "＝", "="), "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || value == "" {
			continue
		}
		old := prior[key]
		if old.id != "" && old.value != value && e.From == c {
			issues = append(issues, StoryIssue{Entry: e.ID, Related: []string{old.id}, Reason: fmt.Sprintf("事实待核对：%s 在第 %d 章为“%s”，第 %d 章为“%s”，请确认是否发生变化", key, order[old.chapter], old.value, order[e.From], value)})
		}
		prior[key] = factValue{e.ID, e.From, value}
	}
	for _, b := range ch.Blocks {
		key, day := storyDay(b.Text)
		if day == 0 {
			continue
		}
		old := latest[key]
		if day < old.day {
			issue := StoryIssue{Entry: old.entry, Block: b.ID, Text: b.Text, Reason: fmt.Sprintf("%s时间倒退至第 %d 天，第 %d 章已到第 %d 天，请核实是否为倒叙", key, day, order[old.chapter], old.day)}
			if old.chapter == c {
				issue.Evidence = []StoryEvidence{{Chapter: c, Block: old.block.ID, Text: old.block.Text}}
			}
			issues = append(issues, issue)
		} else {
			latest[key] = moment{day: day, chapter: c, block: b}
		}
	}
	rows, err := tx.Query(`SELECT body FROM story_entries WHERE json_extract(body,'$.name')='习得' AND stale=0`)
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
	var routes []StoryEntry
	entries := map[string]StoryEntry{}
	for _, e := range list {
		entries[e.ID] = e
		if e.Status != "已确认" || e.Stale || names[e.Left] == "" || names[e.Right] == "" {
			continue
		}
		if e.Kind == "路线" {
			routes = append(routes, e)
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
			if e.Name == "克制" || e.Layer == "技能克制" {
				reason = reviewWeather(b.Text, names[e.Left], names[e.Right], e.Detail)
			}
			if reason != "" {
				issues = append(issues, StoryIssue{Entry: e.ID, Block: b.ID, Text: b.Text, Reason: reason})
			}
		}
	}
	if len(routes) > 0 {
		for _, b := range ch.Blocks {
			for _, sentence := range strings.FieldsFunc(b.Text, func(r rune) bool { return strings.ContainsRune("。！？；\n", r) }) {
				if issue, ok := reviewJourney(sentence, names, routes); ok {
					issue.Block, issue.Text = b.ID, b.Text
					issues = append(issues, issue)
				}
			}
		}
	}
	for i, issue := range issues {
		for _, id := range append([]string{issue.Entry}, issue.Related...) {
			e := entries[id]
			if e.Revision != "" {
				proof, err := storyEvidence(tx, e)
				if err != nil {
					return nil, err
				}
				issues[i].Evidence = append(issues[i].Evidence, proof)
			}
		}
	}
	return issues, nil
}
