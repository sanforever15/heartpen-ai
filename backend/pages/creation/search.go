package creation

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"heartpen-ai/internal/store"
)

type DraftMatch struct {
	Chapter   string `json:"chapter"`
	Version   int    `json:"version"`
	Block     string `json:"block"`
	Paragraph int    `json:"paragraph"`
	Offset    int    `json:"offset"`
	Before    string `json:"before"`
	After     string `json:"after"`
}

type DraftMatches struct {
	Total int          `json:"total"`
	Limit int          `json:"limit"`
	Items []DraftMatch `json:"items"`
}

// ponytail: 按目录逐章扫描当前稿，若大作品实测变慢再引入随草稿更新的索引。
func (a *Creation) SearchDrafts(book, query string, offset int) (DraftMatches, error) {
	var out DraftMatches
	if book == "" || book != a.Store.ActiveProject() {
		return out, errors.New("请先打开当前作品")
	}
	if offset < 0 || strings.TrimSpace(query) == "" || !utf8.ValidString(query) || utf8.RuneCountInString(query) > 128 || strings.ContainsAny(query, "\r\n\x00") {
		return out, errors.New("请输入 1 至 128 个字符的单行关键词，并检查分页位置")
	}
	db, err := a.Store.Project(book)
	if err != nil {
		return out, err
	}
	tx, err := db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err = CheckChapters(tx); err != nil {
		return out, err
	}
	rows, err := tx.Query("SELECT id,title,version,blocks_json,words FROM sections JOIN drafts ON id=chapter_id ORDER BY sort_key")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Limit = 30
	out.Items = []DraftMatch{}
	queryUnits := len(utf16.Encode([]rune(query)))
	for rows.Next() {
		var id, title, raw string
		var version, words int
		if err = rows.Scan(&id, &title, &version, &raw, &words); err != nil {
			return DraftMatches{}, err
		}
		blocks, e := store.DecodeBlocks(raw, &words)
		if e != nil {
			return DraftMatches{}, fmt.Errorf("《%s》正文异常，请核对备份：%w", title, e)
		}
		for i, b := range blocks {
			first := out.Total
			out.Total += strings.Count(b.Text, query)
			if out.Total <= offset || first == out.Total || len(out.Items) == out.Limit {
				continue
			}
			// Go 按字节查找，浏览器文本框按 UTF-16 定位。只为命中当前页的段落生成片段。
			pos, units := 0, 0
			for n := first; n < out.Total && len(out.Items) < out.Limit; n++ {
				at := pos + strings.Index(b.Text[pos:], query)
				end := at + len(query)
				for _, r := range b.Text[pos:at] {
					units += utf16.RuneLen(r)
				}
				if n >= offset {
					left, right := at, end
					for j := 0; j < 24 && left > 0; j++ {
						_, size := utf8.DecodeLastRuneInString(b.Text[:left])
						left -= size
					}
					for j := 0; j < 36 && right < len(b.Text); j++ {
						_, size := utf8.DecodeRuneInString(b.Text[right:])
						right += size
					}
					out.Items = append(out.Items, DraftMatch{id, version, b.ID, i + 1, units, b.Text[left:at], b.Text[end:right]})
				}
				units += queryUnits
				pos = end
			}
		}
	}
	if err = rows.Err(); err != nil {
		return DraftMatches{}, err
	}
	if book != a.Store.ActiveProject() {
		return DraftMatches{}, errors.New("作品已切换，请重新查找")
	}
	return out, nil
}
