package creation

import (
	"database/sql"
	"errors"
	"strings"
)

func RangeText(a *Creation, book, first, last string, md bool) (string, error) {
	db, e := a.Store.Project(book)
	if e != nil {
		return "", e
	}
	tx, e := db.Begin()
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	rows, e := tx.Query("SELECT id FROM sections WHERE sort_key BETWEEN (SELECT sort_key FROM sections WHERE id=?) AND (SELECT sort_key FROM sections WHERE id=?) ORDER BY sort_key", first, last)
	if e != nil {
		return "", e
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return "", e
		}
		ids = append(ids, id)
	}
	if e = rows.Err(); e != nil {
		return "", e
	}
	if len(ids) == 0 {
		return "", errors.New("请按目录顺序选择起止章节")
	}
	var out strings.Builder
	for _, id := range ids {
		c, e := ChapterRow(tx, id)
		if e == sql.ErrNoRows {
			return "", errors.New("导出范围内有章节缺少正文，请核对原库或备份")
		}
		if e != nil {
			return "", e
		}
		if md {
			out.WriteString("## ")
		}
		out.WriteString(c.Title + "\n")
		for _, b := range c.Blocks {
			out.WriteString(b.Text + "\n")
		}
		out.WriteByte('\n')
	}
	return out.String(), nil
}

func (a *Creation) ExportRange(book, first, last string, md bool) (bool, error) {
	text, e := RangeText(a, book, first, last, md)
	if e != nil {
		return false, e
	}
	ext := ".txt"
	if md {
		ext = ".md"
	}
	return a.Store.WriteFile("心笔正文", ext, []byte(text))
}

func (a *Creation) ExportProject(id, cid string, markdown bool) (bool, error) {
	if cid != "" {
		return a.ExportRange(id, cid, cid, markdown)
	}
	sections, err := a.ListSections(id)
	if err != nil {
		return false, err
	}
	if len(sections) == 0 {
		return false, errors.New("没有可导出的章节")
	}
	return a.ExportRange(id, sections[0].ID, sections[len(sections)-1].ID, markdown)
}

func (a *Creation) SaveCopy(text string) (bool, error) {
	return a.Store.WriteFile("待保存草稿", ".txt", []byte(text))
}
