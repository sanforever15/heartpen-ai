package shared

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"heartpen-ai/internal/store"
)

func (a *Shared) ExportReadable(id string) (bool, error) {
	reader := &store.State{Ctx: a.Store.Ctx, Root: a.Store.Root, Books: make(map[string]*sql.DB), ReadOnly: true}
	defer reader.Close()
	text, err := RescueText(&Shared{Store: reader}, id)
	if err != nil {
		return false, err
	}
	return a.Store.WriteFile("心笔抢救副本", ".txt", []byte(text))
}

func RescueText(a *Shared, id string) (string, error) {
	db, err := a.Store.Project(id)
	if err != nil {
		return "", err
	}
	rows, err := db.Query(`SELECT title,blocks_json,words FROM sections LEFT JOIN drafts ON id=chapter_id ORDER BY sort_key`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var text strings.Builder
	text.WriteString("【抢救副本】正文可能不完整，请对照备份核实。\n\n")
	readable := false
	for rows.Next() {
		var title string
		var raw []byte
		var words *int
		if err = rows.Scan(&title, &raw, &words); err != nil {
			return "", err
		}
		text.WriteString(title + "\n")
		if raw == nil {
			text.WriteString("【缺少正文】\n\n")
			continue
		}
		blocks, decodeErr := store.DecodeBlocks(string(raw), words)
		if decodeErr != nil {
			text.WriteString("【正文异常，请核对原稿】\n")
			var parts []json.RawMessage
			if json.Unmarshal(raw, &parts) != nil {
				continue
			}
			for _, part := range parts {
				var b struct{ Text *string }
				if json.Unmarshal(part, &b) == nil && b.Text != nil {
					text.WriteString(*b.Text + "\n")
					readable = true
				} else {
					text.WriteString("【段落无法读取】\n")
				}
			}
			text.WriteByte('\n')
			continue
		}
		for _, b := range blocks {
			text.WriteString(b.Text + "\n")
		}
		text.WriteByte('\n')
		readable = true
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	if !readable {
		return "", errors.New("没有可读取的正文，请保留原库并核对备份")
	}
	return text.String(), nil
}
