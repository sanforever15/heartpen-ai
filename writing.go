package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Block struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type Section struct {
	Before  string `json:"before,omitempty"`
	ID      string `json:"id"`
	Title   string `json:"title"`
	Volume  string `json:"volume"`
	Outline string `json:"outline"`
	Words   int    `json:"words"`
}
type Chapter struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Volume     string  `json:"volume"`
	Outline    string  `json:"outline"`
	Blocks     []Block `json:"blocks"`
	Version    int     `json:"version"`
	RevisionID string  `json:"revisionId"`
	Updated    string  `json:"updated"`
}
type Revision struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Created string `json:"created"`
	Version int    `json:"version"`
}

func encodeBlocks(blocks []Block) (string, int, error) {
	words, err := validateBlocks(blocks)
	if err != nil {
		return "", 0, err
	}
	data, err := json.Marshal(blocks)
	return string(data), words, err
}

func validateBlocks(blocks []Block) (int, error) {
	words := 0
	seen := map[string]bool{}
	if len(blocks) < 1 || len(blocks) > 100000 {
		return 0, errors.New("INVALID_INPUT 段落数量无效，请分章")
	}
	size := 0
	for _, b := range blocks {
		size += len(b.Text)
		if strings.TrimSpace(b.ID) == "" || len(b.ID) > 128 || seen[b.ID] || size > 16<<20 {
			return 0, errors.New("INVALID_INPUT 段落标识无效、重复或单章超过 16 MB")
		}
		seen[b.ID] = true
		for _, r := range b.Text {
			if !unicode.IsSpace(r) {
				words++
			}
		}
	}
	return words, nil
}

func decodeBlocks(raw string, words *int) ([]Block, error) {
	// 空字符串是合法的空白段落，缺失字段和 null 则不能当成空白。
	var stored []struct {
		ID   string  `json:"id"`
		Text *string `json:"text"`
	}
	if !utf8.ValidString(raw) || json.Unmarshal([]byte(raw), &stored) != nil {
		return nil, errors.New("正文格式错误")
	}
	blocks := make([]Block, len(stored))
	for i, b := range stored {
		if b.Text == nil {
			return nil, errors.New("段落缺少文本")
		}
		blocks[i] = Block{b.ID, *b.Text}
	}
	n, err := validateBlocks(blocks)
	if err != nil {
		return nil, err
	}
	if words != nil && n != *words {
		return nil, errors.New("正文字数与记录不符")
	}
	return blocks, nil
}
func insertSection(tx *sql.Tx, s Section, blocks []Block) error {
	body, n, e := encodeBlocks(blocks)
	if e != nil {
		return e
	}
	_, e = tx.Exec("INSERT INTO sections VALUES(?,?,(SELECT coalesce(max(sort_key),0)+1 FROM sections),?,?)", s.ID, s.Title, s.Volume, s.Outline)
	if e != nil {
		return e
	}
	_, e = tx.Exec("INSERT INTO drafts VALUES(?,0,?,?,?)", s.ID, body, n, nowText())
	return e
}

// 规划只在首次保存时建表，旧作品和只读作品无需迁移。
const planSchema = `CREATE TABLE IF NOT EXISTS writing_plans(
 scope TEXT PRIMARY KEY NOT NULL CHECK(scope='总纲' OR (scope GLOB '卷/?*' AND length(CAST(scope AS BLOB))<=516) OR scope GLOB '场景/?*'),
 body TEXT NOT NULL CHECK(length(CAST(body AS BLOB)) BETWEEN 1 AND 1000000))`

func hasPlans(db rowReader) (bool, error) {
	var ok bool
	err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='writing_plans')").Scan(&ok)
	return ok, err
}

func (a *App) ListPlans(p string) (map[string]string, error) {
	db, e := a.project(p)
	if e != nil {
		return nil, e
	}
	out := map[string]string{}
	if ok, e := hasPlans(db); e != nil || !ok {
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

func (a *App) SavePlan(p, key, body string) error {
	if len(body) > 1000000 || len(key) > 516 || strings.ContainsRune(key, 0) {
		return errors.New("规划名称或正文过长")
	}
	db, e := a.project(p)
	if e != nil {
		return e
	}
	tx, e := beginEdit(db)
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
	if _, e = tx.Exec(planSchema); e != nil {
		return e
	}
	if strings.TrimSpace(body) == "" {
		_, e = tx.Exec("DELETE FROM writing_plans WHERE scope=?", key)
	} else {
		_, e = tx.Exec("INSERT OR REPLACE INTO writing_plans VALUES(?,?)", key, body)
	}
	if e != nil {
		return e
	}
	return tx.Commit()
}

func (a *App) PreviewSplit(p, cid string) (Chapter, error) {
	return a.readChapter(p, cid)
}

func (a *App) SplitChapter(p, cid string, base, at int, title string) (Section, error) {
	var next Section
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 1024 {
		return next, errors.New("请填写新章标题")
	}
	db, e := a.project(p)
	if e != nil {
		return next, e
	}
	tx, e := beginEdit(db)
	if e != nil {
		return next, e
	}
	defer tx.Rollback()
	c, e := chapterRow(tx, cid)
	if e != nil {
		return next, e
	}
	if c.Version != base || at < 1 || at >= len(c.Blocks) {
		return next, errors.New("拆分位置或正文已变化，请重新预览")
	}
	next = Section{ID: newID(), Title: title, Volume: c.Volume}
	if _, e = saveTx(tx, cid, base, c.Blocks[:at], newID(), "拆章"); e != nil {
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

func (a *App) SaveSection(id string, s Section) (Section, error) {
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
	db, e := a.project(id)
	if e != nil {
		return s, e
	}
	if strings.TrimSpace(s.Title) == "" || len(s.Title) > 1024 || len(s.Volume) > 512 || len(s.Outline) > 1000000 {
		return s, errors.New("请检查章名与大纲长度")
	}
	tx, e := beginEdit(db)
	if e != nil {
		return s, e
	}
	defer tx.Rollback()
	if s.ID == "" {
		s.ID = newID()
		e = insertSection(tx, s, []Block{{newID(), ""}})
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
	return s, tx.Commit()
}

// 先核对完整目录，避免内连接静默丢掉没有草稿的首章或尾章。
func checkChapters(db rowReader) error {
	var missing string
	var valid bool
	err := db.QueryRow(`SELECT coalesce((SELECT title FROM sections s LEFT JOIN drafts d ON d.chapter_id=s.id
 WHERE d.chapter_id IS NULL ORDER BY s.sort_key LIMIT 1),''),
 count(*)>0 AND count(*)=count(DISTINCT sort_key) AND min(sort_key)=1 AND max(sort_key)=count(*)
 AND count(*)=(SELECT count(*) FROM drafts) AND EXISTS(SELECT 1 FROM sections WHERE id=(SELECT last_id FROM project_meta))
 FROM sections`).Scan(&missing, &valid)
	if err != nil {
		return err
	}
	if missing != "" {
		return fmt.Errorf("《%s》缺少正文，请保留原库并从备份恢复", missing)
	}
	if !valid {
		return errors.New("作品目录、草稿或上次打开位置不完整，请核对备份")
	}
	return nil
}

// 书架、打开作品和恢复时逐章检查。切章时只校验当前章。
func checkBodies(db storyReader, history bool) error {
	query := "SELECT title,blocks_json,coalesce(words,-1) FROM sections JOIN drafts ON chapter_id=id"
	if history {
		query = "SELECT s.title || '（历史版本 ' || r.version || '）', r.blocks_json, NULL FROM revisions r LEFT JOIN sections s ON s.id=r.chapter_id"
	}
	rows, err := db.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var title, raw string
		var words *int
		if err = rows.Scan(&title, &raw, &words); err != nil {
			return err
		}
		if _, err = decodeBlocks(raw, words); err != nil {
			return fmt.Errorf("《%s》正文异常，请核对备份：%w", title, err)
		}
	}
	return rows.Err()
}

func (a *App) ListSections(id string) ([]Section, error) {
	db, e := a.project(id)
	if e != nil {
		return nil, e
	}
	tx, e := db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = checkChapters(tx); e != nil {
		return nil, e
	}
	rows, e := tx.Query("SELECT id,title,volume,outline,words FROM sections JOIN drafts ON id=chapter_id ORDER BY sort_key")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []Section{}
	for rows.Next() {
		var s Section
		if e = rows.Scan(&s.ID, &s.Title, &s.Volume, &s.Outline, &s.Words); e != nil {
			return nil, e
		}
		list = append(list, s)
	}
	return list, rows.Err()
}
func (a *App) MoveSection(id, cid string, direction int) ([]Section, error) {
	if direction != 1 && direction != -1 {
		return nil, errors.New("方向无效")
	}
	db, e := a.project(id)
	if e != nil {
		return nil, e
	}
	tx, e := beginEdit(db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRow("SELECT sort_key FROM sections WHERE id=?", cid).Scan(&n); e != nil {
		return nil, e
	}
	r, e := tx.Exec("UPDATE sections SET sort_key=CASE sort_key WHEN ? THEN ? ELSE ? END WHERE sort_key IN (?,?)", n, n+direction, n, n, n+direction)
	if e != nil {
		return nil, e
	}
	if count, _ := r.RowsAffected(); count != 2 {
		return nil, errors.New("已经在目录边界")
	}
	if e = checkStoryTiming(tx); e != nil {
		return nil, e
	}
	order, e := storyOrder(tx)
	if e != nil {
		return nil, e
	}
	first := min(n, n+direction)
	var start string
	for chapter, pos := range order {
		if pos == first {
			start = chapter
			break
		}
	}
	// 相邻交换可能令关系早于端点登场，或令结束章排到生效章之前。
	var invalid bool
	e = tx.QueryRow(`SELECT EXISTS(
		SELECT 1 FROM story_entries r JOIN sections s ON s.id=r.chapter
		LEFT JOIN sections last ON last.id=json_extract(r.body,'$.to')
		WHERE s.sort_key BETWEEN ? AND ? AND json_extract(r.body,'$.kind') IN ('关系','路线')
		AND (last.sort_key<s.sort_key OR 2<>(
			SELECT count(DISTINCT e.id) FROM story_entries e JOIN sections t ON t.id=e.chapter
			WHERE e.id IN (json_extract(r.body,'$.left'),json_extract(r.body,'$.right')) AND t.sort_key<=s.sort_key
		)))`, first, first+1).Scan(&invalid)
	if e != nil {
		return nil, e
	}
	if invalid {
		return nil, errors.New("调序会使关系早于端点登场或结束章早于生效章，请先调整关系")
	}
	if e = validateStoryEdges(tx, order, start); e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return a.ListSections(id)
}

type rowReader interface{ QueryRow(string, ...any) *sql.Row }

func chapterRow(db rowReader, cid string) (c Chapter, e error) {
	var raw string
	var words int
	e = db.QueryRow("SELECT id,title,volume,outline,version,blocks_json,updated_at,words FROM sections JOIN drafts ON id=chapter_id WHERE id=?", cid).Scan(&c.ID, &c.Title, &c.Volume, &c.Outline, &c.Version, &raw, &c.Updated, &words)
	if e == nil {
		c.Blocks, e = decodeBlocks(raw, &words)
		if e != nil {
			e = fmt.Errorf("《%s》正文异常，请核对备份：%w", c.Title, e)
		}
	}
	return
}
func (a *App) readChapter(id, cid string) (Chapter, error) {
	db, e := a.project(id)
	if e != nil {
		return Chapter{}, e
	}
	return chapterRow(db, cid)
}
func (a *App) ReadChapter(id, cid string) (Chapter, error) {
	c, e := a.readChapter(id, cid)
	if e != nil {
		return c, e
	}
	db, e := a.project(id)
	if e == nil {
		_, e = db.Exec("UPDATE project_meta SET last_id=? WHERE last_id<>?", cid, cid)
	}
	return c, e
}

// 保存和 AI 撤销预览都在证据失效前，按最早关联设定的生效章确定摘要范围。
const evidenceSummaryScope = `chapter IN (
	SELECT id FROM sections WHERE sort_key >= (
		SELECT min(s.sort_key) FROM story_entries e JOIN sections s ON s.id=e.chapter
		JOIN revisions r ON r.id=e.revision WHERE r.chapter_id=? AND e.stale=0))`

// 操作号与请求内容绑定，超时重试时不重复写入或生成历史。
func saveTx(tx *sql.Tx, cid string, base int, blocks []Block, op, source string) (Chapter, error) {
	c, e := chapterRow(tx, cid)
	if e != nil {
		return c, e
	}
	if op == "" || len(op) > 256 {
		return c, errors.New("保存操作号无效")
	}
	raw, n, e := encodeBlocks(blocks)
	if e != nil {
		return c, e
	}
	input, _ := json.Marshal([]any{cid, base, raw, source})
	hash := sha256.Sum256(input)
	var previous []byte
	var version int
	e = tx.QueryRow("SELECT request_hash,version,revision_id FROM operations WHERE id=?", op).Scan(&previous, &version, &c.RevisionID)
	if e == nil {
		if !bytes.Equal(previous, hash[:]) {
			return c, errors.New("操作号重复使用")
		}
		var result string
		var saved Chapter
		e = tx.QueryRow("SELECT result FROM story_receipts WHERE operation=? AND request='章节保存'", op).Scan(&result)
		if e != nil && e != sql.ErrNoRows {
			return Chapter{}, e
		}
		if e == sql.ErrNoRows || json.Unmarshal([]byte(result), &saved) != nil || saved.ID != cid || saved.Version != version || saved.RevisionID != c.RevisionID || saved.Updated == "" || saved.Title == "" {
			return Chapter{}, errors.New("保存回执缺失或异常，请重新加载并核对现稿")
		}
		saved.Blocks = blocks
		return saved, nil
	}
	if e != sql.ErrNoRows {
		return c, e
	}
	if c.Version != base {
		return c, errors.New("REV_CONFLICT 章节已更新，请先另存本地内容并重新加载")
	}
	if !slices.Equal(c.Blocks, blocks) {
		_, e = tx.Exec("UPDATE summaries SET stale=1 WHERE stale=0 AND "+evidenceSummaryScope, cid)
		if e != nil {
			return c, e
		}
	}
	c.Version++
	c.Blocks = blocks
	c.Updated = nowText()
	if source != "" {
		// 覆盖或恢复前保留尚未进入历史的手写草稿。
		_, e = tx.Exec(`INSERT INTO revisions SELECT ?,chapter_id,version,'变更前草稿',blocks_json,updated_at FROM drafts
 WHERE chapter_id=? AND blocks_json<>? AND NOT EXISTS(SELECT 1 FROM revisions WHERE chapter_id=? AND version=?)`, newID(), cid, raw, cid, base)
		if e != nil {
			return c, e
		}
		c.RevisionID = newID()
		_, e = tx.Exec("INSERT INTO revisions VALUES(?,?,?,?,?,?)", c.RevisionID, cid, c.Version, source, raw, c.Updated)
		if e != nil {
			return c, e
		}
	}
	e = tx.QueryRow("UPDATE drafts SET blocks_json=?,words=?,updated_at=?,version=version+1 WHERE chapter_id=? AND version=? AND (SELECT status FROM project_meta)='在写' RETURNING version", raw, n, c.Updated, cid, base).Scan(&c.Version)
	if e != nil {
		return c, e
	}
	_, e = tx.Exec("INSERT INTO operations VALUES(?,?,?,?)", op, hash[:], c.Version, c.RevisionID)
	if e == nil && (source == "" || source == "手动保存") {
		// 正文已绑定请求哈希，只保存首次响应的章节信息。定稿、恢复和改稿由调用方记录回执。
		saved := c
		saved.Blocks = nil
		result, err := json.Marshal(saved)
		if err != nil {
			return c, err
		}
		_, e = tx.Exec("INSERT INTO story_receipts VALUES(?,'章节保存',?)", op, string(result))
	}
	return c, e
}
func (a *App) saveChapter(id, cid string, base int, blocks []Block, op, source string) (result Chapter, err error) {
	defer translateSaveError(&err)
	db, e := a.project(id)
	if e != nil {
		return Chapter{}, e
	}
	tx, e := beginEdit(db)
	if e != nil {
		return Chapter{}, e
	}
	defer tx.Rollback()
	c, e := saveTx(tx, cid, base, blocks, op, source)
	if e != nil {
		return Chapter{}, e
	}
	return c, tx.Commit()
}
func translateSaveError(err *error) {
	var sqliteErr interface{ Code() int }
	if errors.As(*err, &sqliteErr) {
		switch sqliteErr.Code() & 255 {
		case 5, 6:
			*err = errors.New("DB_BUSY 数据库正忙，请稍后重试或另存副本")
		case 13:
			*err = errors.New("DISK_FULL 可用空间不足，请清理空间后重试或另存到其他磁盘")
		}
	}
}
func (a *App) SaveDraft(id, cid string, base int, blocks []Block, op string) (Chapter, error) {
	return a.saveChapter(id, cid, base, blocks, op, "")
}
func (a *App) CreateRevision(id, cid string, base int, blocks []Block, op string) (Chapter, error) {
	return a.saveChapter(id, cid, base, blocks, op, "手动保存")
}
func (a *App) ListRevisions(id, cid string) ([]Revision, error) {
	db, e := a.project(id)
	if e != nil {
		return nil, e
	}
	rows, e := db.Query("SELECT id,source,created_at,version FROM revisions WHERE chapter_id=? ORDER BY version DESC", cid)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []Revision{}
	for rows.Next() {
		var v Revision
		if e = rows.Scan(&v.ID, &v.Source, &v.Created, &v.Version); e != nil {
			return nil, e
		}
		list = append(list, v)
	}
	return list, rows.Err()
}
func (a *App) CompareRevisions(id, cid, revision string) (blocks []Block, e error) {
	db, e := a.project(id)
	if e != nil {
		return nil, e
	}
	return revisionBlocks(db, cid, revision)
}
func revisionBlocks(db rowReader, cid, revision string) (blocks []Block, e error) {
	var raw string
	if e = db.QueryRow("SELECT blocks_json FROM revisions WHERE id=? AND chapter_id=?", revision, cid).Scan(&raw); e == nil {
		blocks, e = decodeBlocks(raw, nil)
	}
	return
}

// 已删段落按历史顺序插回相邻的存续段之间，现稿中的新段和未选段保持原序。
func restoreBlocks(current, old []Block, selected []int) ([]Block, error) {
	pick := make([]bool, len(old))
	for _, i := range selected {
		if i < 0 || i >= len(old) || pick[i] {
			return nil, errors.New("请选择有效且不重复的段落")
		}
		pick[i] = true
	}
	pos := make(map[string]int, len(current))
	for i, b := range current {
		pos[b.ID] = i
	}
	before := map[int][]Block{}
	var pending []Block
	prev := -1
	for i, b := range old {
		j, ok := pos[b.ID]
		if !ok {
			if pick[i] {
				pending = append(pending, b)
			}
			continue
		}
		if len(pending) > 0 {
			if prev >= j {
				return nil, errors.New("前后段落顺序已改变，请手动插入已删段落")
			}
			before[j] = pending
			pending = nil
		}
		if pick[i] {
			current[j] = b
		}
		prev = j
	}
	if len(pending) > 0 {
		if prev < 0 || before[prev+1] != nil {
			return nil, errors.New("找不到相邻段落，请手动插入或确认整章恢复")
		}
		before[prev+1] = pending
	}
	if len(before) == 0 {
		return current, nil
	}
	out := make([]Block, 0, len(current)+len(selected))
	for j, b := range current {
		out = append(out, before[j]...)
		out = append(out, b)
	}
	return append(out, before[len(current)]...), nil
}

func (a *App) RestoreRevision(id, cid string, base int, revision string, selected []int, op string) (ch Chapter, err error) {
	defer translateSaveError(&err)
	if op == "" || len(op) > 256 || len(selected) > 100000 {
		return ch, errors.New("恢复请求无效")
	}
	db, e := a.project(id)
	if e != nil {
		return ch, e
	}
	tx, e := beginEdit(db)
	if e != nil {
		return ch, e
	}
	defer tx.Rollback()
	if len(selected) == 0 {
		selected = nil
	}
	request, _ := json.Marshal([]any{"版本恢复", cid, base, revision, selected})
	var previous, result string
	e = tx.QueryRow("SELECT request,result FROM story_receipts WHERE operation=?", op).Scan(&previous, &result)
	if e == nil {
		if previous != string(request) {
			return ch, errors.New("操作号重复使用")
		}
		err = json.Unmarshal([]byte(result), &ch)
		return ch, err
	}
	if e != sql.ErrNoRows {
		return ch, e
	}
	blocks, e := revisionBlocks(tx, cid, revision)
	if e != nil {
		return ch, e
	}
	if len(selected) > 0 {
		current, e := chapterRow(tx, cid)
		if e != nil {
			return ch, e
		}
		blocks, e = restoreBlocks(current.Blocks, blocks, selected)
		if e != nil {
			return ch, e
		}
	}
	ch, e = saveTx(tx, cid, base, blocks, op, "版本恢复")
	if e != nil {
		return Chapter{}, e
	}
	body, e := json.Marshal(ch)
	if e != nil {
		return Chapter{}, e
	}
	if _, e = tx.Exec("INSERT INTO story_receipts VALUES(?,?,?)", op, string(request), string(body)); e != nil {
		return Chapter{}, e
	}
	return ch, tx.Commit()
}
