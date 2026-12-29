package creation

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"heartpen-ai/internal/store"
)

type ReplacementChapter struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Volume  string `json:"volume"`
	Version int    `json:"version"`
	Count   int    `json:"count"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Final   bool   `json:"final"`
}

type ReplacementPreview struct {
	Conflict  string               `json:"conflict,omitempty"`
	Scope     string               `json:"scope"`
	Query     string               `json:"query"`
	Value     string               `json:"value"`
	Stamp     string               `json:"stamp"`
	UndoStamp string               `json:"undoStamp,omitempty"`
	Total     int                  `json:"total"`
	Chapters  []ReplacementChapter `json:"chapters"`
}

func (a *Creation) PreviewReplacement(book, scope, query, value string) (ReplacementPreview, error) {
	return a.replaceDrafts(book, scope, query, value, "", nil, nil)
}

func (a *Creation) ApplyReplacement(book, scope, query, value, stamp string) error {
	if len(stamp) != 64 {
		return errors.New("请先预览替换范围")
	}
	_, err := a.replaceDrafts(book, scope, query, value, stamp, nil, nil)
	return err
}

func (a *Creation) ApplySelectedReplacement(book, query, value, stamp string, selected []string) error {
	if len(stamp) != 64 || len(selected) == 0 {
		return errors.New("请先预览并勾选需要替换的章节")
	}
	_, err := a.replaceDrafts(book, "*", query, value, stamp, selected, nil)
	return err
}

func (a *Creation) ApplyReviewedReplacement(book, scope, query, value, stamp string, selected []string, skipped map[string][]int) error {
	if len(stamp) != 64 || len(selected) == 0 || len(skipped) == 0 {
		return errors.New("请先核对替换位置")
	}
	_, err := a.replaceDrafts(book, scope, query, value, stamp, selected, skipped)
	return err
}

func (a *Creation) replaceDrafts(book, scope, query, value, stamp string, selected []string, skipped map[string][]int) (out ReplacementPreview, err error) {
	defer translateSaveError(&err)
	if book == "" || book != a.Store.ActiveProject() || scope == "" {
		return out, errors.New("请先打开作品并选择替换范围")
	}
	if strings.TrimSpace(query) == "" || value == "" || query == value {
		return out, errors.New("查找词和替换文字不能为空或相同")
	}
	for _, s := range []string{query, value} {
		if !utf8.ValidString(s) || utf8.RuneCountInString(s) > 128 || strings.ContainsAny(s, "\r\n\x00") {
			return out, errors.New("批量替换仅支持 1 至 128 个字符的单行文字")
		}
	}
	db, err := a.Store.Project(book)
	if err != nil {
		return out, err
	}
	tx, err := store.BeginEdit(db)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()

	// 同一预览重试只读回执，避免替换词包含原词时重复写入。
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	terms := []string{book, scope, query, value}
	encoder.Encode(terms)
	request := fmt.Sprintf("%x", hash.Sum(nil))
	// 全书预览仍按完整范围核对，撤销只校验实际勾选的章节。
	subset := sha256.New()
	chosen := json.NewEncoder(subset)
	if selected != nil {
		chosen.Encode(terms)
		parts := []any{terms, selected}
		if skipped != nil {
			parts = append(parts, skipped)
		}
		data, _ := json.Marshal(parts)
		request = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	op := "批量替换:" + stamp
	if stamp != "" {
		var previous, result string
		err = tx.QueryRow("SELECT request,result FROM story_receipts WHERE operation=?", op).Scan(&previous, &result)
		if err == nil {
			if result == "已撤销" {
				return out, errors.New("该批替换已撤销，请重新预览")
			}
			if previous != request {
				return out, errors.New("替换条件已变化，请重新预览")
			}
			return out, nil
		}
		if err != sql.ErrNoRows {
			return out, err
		}
	}
	if err = CheckChapters(tx); err != nil {
		return out, err
	}
	rows, err := tx.Query(`SELECT id,title,volume,version,blocks_json,words,coalesce(f.stale=0,0)
		FROM sections JOIN drafts ON id=chapter_id LEFT JOIN story_finals f ON f.chapter=id
		WHERE ?='*' OR id=? ORDER BY sort_key`, scope, scope)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Scope, out.Query, out.Value = scope, query, value
	out.Chapters = []ReplacementChapter{}
	reviewed := 0
	for rows.Next() {
		var c ReplacementChapter
		var raw string
		var words int
		if err = rows.Scan(&c.ID, &c.Title, &c.Volume, &c.Version, &raw, &words, &c.Final); err != nil {
			return out, err
		}
		blocks, e := store.DecodeBlocks(raw, &words)
		if e != nil {
			return out, fmt.Errorf("《%s》正文异常：%w", c.Title, e)
		}
		size := 0
		for _, b := range blocks {
			n := strings.Count(b.Text, query)
			size += len(b.Text) + n*(len(value)-len(query))
			if n > 0 && c.Count == 0 {
				at := strings.Index(b.Text, query)
				c.Before, c.After = matchContext(b.Text, at, at+len(query))
				c.Before, c.After = strings.Clone(c.Before), strings.Clone(c.After)
			}
			c.Count += n
		}
		if size > 16<<20 {
			return out, fmt.Errorf("替换后《%s》超过 16 MB，请缩短替换文字", c.Title)
		}
		if c.Count > 0 {
			digest := sha256.Sum256([]byte(raw))
			encoder.Encode(c)
			encoder.Encode(digest)
			if selected != nil {
				i := len(out.Chapters)
				if i >= len(selected) || selected[i] != c.ID {
					continue
				}
				if skip, ok := skipped[c.ID]; ok {
					if err = c.excludeMatches(blocks, query, skip); err != nil {
						return out, err
					}
					reviewed++
				}
				chosen.Encode(c)
				chosen.Encode(digest)
			}
			out.Total += c.Count
			out.Chapters = append(out.Chapters, c)
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if book != a.Store.ActiveProject() {
		return out, errors.New("作品已切换，请重新预览")
	}
	out.Stamp = fmt.Sprintf("%x", hash.Sum(nil))
	if stamp == "" {
		return out, nil
	}
	if out.Stamp != stamp || out.Total == 0 {
		return out, errors.New("正文或替换条件已变化，请重新预览")
	}
	if selected != nil {
		if len(out.Chapters) != len(selected) || reviewed != len(skipped) {
			return out, errors.New("勾选章节与预览不符，请重新预览")
		}
		out.UndoStamp = fmt.Sprintf("%x", subset.Sum(nil))
	}

	// 逐章读取和留档，所有章节和回执在同一事务内提交。
	var last string
	if err = tx.QueryRow("SELECT last_id FROM project_meta").Scan(&last); err != nil {
		return out, err
	}
	for _, c := range out.Chapters {
		current, e := ChapterRow(tx, c.ID)
		if e != nil {
			return out, e
		}
		replaceMatches(current.Blocks, query, value, skipped[c.ID])
		if _, err = SaveTx(tx, c.ID, c.Version, current.Blocks, store.NewID(), "批量替换"); err != nil {
			return out, err
		}
	}
	if _, err = tx.Exec("UPDATE project_meta SET last_id=?", last); err != nil {
		return out, err
	}
	if _, err = tx.Exec("INSERT INTO story_receipts VALUES(?,?,?)", op, request, "已完成"); err != nil {
		return out, err
	}
	// 只保留最近一批的清单，原文复用各章已有的历史版本。
	data, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO story_receipts VALUES('最近批量替换',?,?)", stamp, string(data)); err != nil {
		return out, err
	}
	if book != a.Store.ActiveProject() {
		return out, errors.New("作品已切换，请重新预览")
	}
	return out, tx.Commit()
}

// 撤销预览展示实际改动的第一处，不能把用户保留的位置列为已替换。
func (c *ReplacementChapter) excludeMatches(blocks []store.Block, query string, skip []int) error {
	if len(skip) == 0 || len(skip) >= c.Count {
		return errors.New("章内替换范围无效，请重新核对")
	}
	first := 1
	for i, n := range skip {
		if n < 1 || n > c.Count || (i > 0 && n <= skip[i-1]) {
			return errors.New("匹配序号无效，请重新核对")
		}
		if n == first {
			first++
		}
	}
	c.Count -= len(skip)
	if first == 1 {
		return nil
	}
	for _, b := range blocks {
		for pos := 0; ; {
			at := strings.Index(b.Text[pos:], query)
			if at < 0 {
				break
			}
			pos += at + len(query)
			first--
			if first == 0 {
				left, right := matchContext(b.Text, pos-len(query), pos)
				c.Before, c.After = strings.Clone(left), strings.Clone(right)
				return nil
			}
		}
	}
	return errors.New("匹配位置已变化，请重新预览")
}

// 跳过序号按章从 1 开始，始终只扫描原文，避免新词中的原词被重复替换。
func replaceMatches(blocks []store.Block, query, value string, skip []int) {
	number := 0
	for i, b := range blocks {
		if len(skip) == 0 {
			blocks[i].Text = strings.ReplaceAll(b.Text, query, value)
			continue
		}
		var text strings.Builder
		rest := b.Text
		for {
			before, after, found := strings.Cut(rest, query)
			text.WriteString(before)
			if !found {
				break
			}
			number++
			if len(skip) > 0 && skip[0] == number {
				text.WriteString(query)
				skip = skip[1:]
			} else {
				text.WriteString(value)
			}
			rest = after
		}
		blocks[i].Text = text.String()
	}
}

func lastReplacement(db rowReader) (batch ReplacementPreview, err error) {
	var stamp, raw string
	err = db.QueryRow("SELECT request,result FROM story_receipts WHERE operation='最近批量替换'").Scan(&stamp, &raw)
	if err == sql.ErrNoRows {
		return batch, nil
	}
	if err != nil {
		return batch, err
	}
	if json.Unmarshal([]byte(raw), &batch) != nil || len(stamp) != 64 || batch.Stamp != stamp || len(batch.Chapters) == 0 {
		return ReplacementPreview{}, errors.New("批量替换记录异常，请核对各章历史")
	}
	return batch, nil
}

func (a *Creation) LastReplacement(book string) (ReplacementPreview, error) {
	if book == "" || book != a.Store.ActiveProject() {
		return ReplacementPreview{}, errors.New("请先打开当前作品")
	}
	db, err := a.Store.Project(book)
	if err != nil {
		return ReplacementPreview{}, err
	}
	batch, err := lastReplacement(db)
	if err != nil || batch.Stamp == "" {
		return batch, err
	}
	rows, err := db.Query("SELECT chapter_id,version FROM drafts")
	if err != nil {
		return batch, err
	}
	defer rows.Close()
	versions := make(map[string]int)
	for rows.Next() {
		var id string
		var version int
		if err = rows.Scan(&id, &version); err != nil {
			return batch, err
		}
		versions[id] = version
	}
	if err = rows.Err(); err != nil {
		return batch, err
	}
	for _, c := range batch.Chapters {
		if versions[c.ID] != c.Version+1 {
			batch.Conflict = fmt.Sprintf("《%s》已有新版本或已移除，无法整批撤销。请在各章历史中核对原文。", c.Title)
			break
		}
	}
	return batch, nil
}

func (a *Creation) UndoReplacement(book, stamp string) (err error) {
	defer translateSaveError(&err)
	if book == "" || book != a.Store.ActiveProject() || len(stamp) != 64 {
		return errors.New("请先核对当前作品的替换记录")
	}
	db, err := a.Store.Project(book)
	if err != nil {
		return err
	}
	tx, err := store.BeginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	op := "批量替换:" + stamp
	var result, last string
	if err = tx.QueryRow("SELECT result FROM story_receipts WHERE operation=?", op).Scan(&result); err != nil {
		if err == sql.ErrNoRows {
			return errors.New("缺少批量替换回执，请核对历史")
		}
		return err
	}
	if result == "已撤销" {
		return nil
	}
	batch, err := lastReplacement(tx)
	if err != nil {
		return err
	}
	if result != "已完成" || stamp != batch.Stamp {
		return errors.New("最近一次替换已变化，请重新核对")
	}
	if err = CheckChapters(tx); err != nil {
		return err
	}
	if err = tx.QueryRow("SELECT last_id FROM project_meta").Scan(&last); err != nil {
		return err
	}

	// 按原预览的顺序校验历史正文。不能用反向替换，原稿里可能早已有替换词。
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	encoder.Encode([]string{book, batch.Scope, batch.Query, batch.Value})
	for _, c := range batch.Chapters {
		var raw string
		err = tx.QueryRow(`SELECT old.blocks_json FROM revisions old
			JOIN drafts d ON d.chapter_id=old.chapter_id AND d.version=old.version+1
			JOIN revisions r ON r.chapter_id=d.chapter_id AND r.version=d.version AND r.blocks_json=d.blocks_json
			WHERE old.chapter_id=? AND old.version=? AND r.source='批量替换'`, c.ID, c.Version).Scan(&raw)
		if err == sql.ErrNoRows {
			return fmt.Errorf("《%s》已改动或历史不完整，整批未撤销，请核对章节历史", c.Title)
		}
		if err != nil {
			return err
		}
		encoder.Encode(c)
		encoder.Encode(sha256.Sum256([]byte(raw)))
		blocks, e := store.DecodeBlocks(raw, nil)
		if e != nil {
			return e
		}
		if _, err = SaveTx(tx, c.ID, c.Version+1, blocks, store.NewID(), "撤销批量替换"); err != nil {
			return err
		}
	}
	expected := stamp
	if batch.UndoStamp != "" {
		expected = batch.UndoStamp
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != expected {
		return errors.New("替换前原文与预览不符，整批未撤销")
	}
	if _, err = tx.Exec("UPDATE project_meta SET last_id=?", last); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE story_receipts SET result='已撤销' WHERE operation=?", op); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM story_receipts WHERE operation='最近批量替换'"); err != nil {
		return err
	}
	if book != a.Store.ActiveProject() {
		return errors.New("作品已切换，整批未撤销")
	}
	return tx.Commit()
}
