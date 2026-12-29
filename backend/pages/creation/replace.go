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
	Stamp    string               `json:"stamp"`
	Total    int                  `json:"total"`
	Chapters []ReplacementChapter `json:"chapters"`
}

func (a *Creation) PreviewReplacement(book, scope, query, value string) (ReplacementPreview, error) {
	return a.replaceDrafts(book, scope, query, value, "")
}

func (a *Creation) ApplyReplacement(book, scope, query, value, stamp string) error {
	if len(stamp) != 64 {
		return errors.New("请先预览替换范围")
	}
	_, err := a.replaceDrafts(book, scope, query, value, stamp)
	return err
}

func (a *Creation) replaceDrafts(book, scope, query, value, stamp string) (out ReplacementPreview, err error) {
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
	encoder.Encode([]string{book, scope, query, value})
	request := fmt.Sprintf("%x", hash.Sum(nil))
	op := "批量替换:" + stamp
	if stamp != "" {
		var previous string
		err = tx.QueryRow("SELECT request FROM story_receipts WHERE operation=?", op).Scan(&previous)
		if err == nil {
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
	out.Chapters = []ReplacementChapter{}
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
			encoder.Encode(c)
			encoder.Encode(sha256.Sum256([]byte(raw)))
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
		for i, b := range current.Blocks {
			current.Blocks[i].Text = strings.ReplaceAll(b.Text, query, value)
		}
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
	if book != a.Store.ActiveProject() {
		return out, errors.New("作品已切换，请重新预览")
	}
	return out, tx.Commit()
}
