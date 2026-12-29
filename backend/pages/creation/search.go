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
	Number    int    `json:"number"`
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
	return a.searchDrafts(book, query, offset, nil, "")
}

// 只读预览时的那一版正文，不改变写作台当前章节。
func (a *Creation) ReviewReplacement(book, chapter, query string, version, offset int) (DraftMatches, error) {
	if chapter == "" || version < 0 {
		return DraftMatches{}, errors.New("请先选择预览中的章节")
	}
	page, err := a.searchDrafts(book, query, offset, nil, chapter)
	if err != nil {
		return DraftMatches{}, err
	}
	if len(page.Items) == 0 || page.Items[0].Version != version {
		return DraftMatches{}, errors.New("章节或匹配位置已变化，请重新预览")
	}
	return page, nil
}

type draftCursor struct {
	chapter           string
	paragraph, offset int
	backward          bool
}

func (a *Creation) StepDraft(book, query, chapter string, paragraph, offset int, backward bool) (DraftMatches, error) {
	return a.searchDrafts(book, query, 0, &draftCursor{chapter, paragraph, offset, backward}, "")
}

func (a *Creation) searchDrafts(book, query string, offset int, cursor *draftCursor, only string) (DraftMatches, error) {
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
	rows, err := tx.Query("SELECT id,title,version,blocks_json,words FROM sections JOIN drafts ON id=chapter_id WHERE ?='' OR id=? ORDER BY sort_key", only, only)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Limit = 30
	if cursor != nil {
		out.Limit = 1
	}
	out.Items = []DraftMatch{}
	var passed bool
	var target, wrap DraftMatch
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
			here := cursor != nil && id == cursor.chapter && i+1 == cursor.paragraph
			if here && store.ByteAt(b.Text, cursor.offset) < 0 {
				return DraftMatches{}, errors.New("正文光标无效，请重新定位")
			}
			behind := !passed
			passed = passed || here
			first := out.Total
			out.Total += strings.Count(b.Text, query)
			if out.Total <= offset || first == out.Total || len(out.Items) == out.Limit {
				continue
			}
			// 正向只需保留光标之前的第一处。确定目标后其余段落只统计总数。
			if cursor != nil && !here && ((passed && target.Number != 0) || (!passed && !cursor.backward && first > 0)) {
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
				hit := DraftMatch{Number: n + 1, Chapter: id, Version: version, Block: b.ID, Paragraph: i + 1, Offset: units}
				if cursor != nil {
					// 到达首尾时循环。反向查找仍按正向非重叠的匹配顺序选取。
					if cursor.backward {
						wrap = hit
						if behind && (!here || units+queryUnits <= cursor.offset) {
							target = hit
						}
					} else {
						if n == 0 {
							wrap = hit
						}
						if passed && (!here || units >= cursor.offset) {
							target = hit
							break
						}
					}
				} else if n >= offset {
					hit.Before, hit.After = matchContext(b.Text, at, end)
					out.Items = append(out.Items, hit)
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
	if cursor != nil {
		if !passed {
			return DraftMatches{}, errors.New("光标所在段落已变化，请重新查找")
		}
		if target.Number == 0 {
			target = wrap
		}
		if target.Number != 0 {
			out.Items = append(out.Items, target)
		}
	}
	return out, nil
}

func matchContext(text string, at, end int) (string, string) {
	left, right := at, end
	for j := 0; j < 24 && left > 0; j++ {
		_, size := utf8.DecodeLastRuneInString(text[:left])
		left -= size
	}
	for j := 0; j < 36 && right < len(text); j++ {
		_, size := utf8.DecodeRuneInString(text[right:])
		right += size
	}
	return text[left:at], text[end:right]
}
