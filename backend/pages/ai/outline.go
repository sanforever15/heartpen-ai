package ai

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
)

var vagueEnding = regexp.MustCompile(`^(?:(?:决定|开始|继续)?(?:进行|展开)?(?:深入|进一步)?调查|(?:揭示|揭开|解开|查明|发现|找到)(?:[\p{Han}]{1,6}的)?(?:真相|谜团|秘密|线索)|真相大白|陷入危机)$`)

// 规划在书末追加，本机核对以书末档案为准。仅检查作者勾选的章纲。
func (a *AI) CheckOutline(project string, chapters []creation.Section) ([]PassageMatch, error) {
	if project != a.Store.ActiveProject() || len(chapters) < 1 || len(chapters) > 30 {
		return nil, errors.New("请在当前作品中选择一至三十章")
	}
	blocks := make([]store.Block, len(chapters))
	positions := map[string]int{}
	for i, ch := range chapters {
		if len(ch.Title) > 1024 || len(ch.Outline) > 12000 || !models.HasVisibleText(ch.Title) || !models.HasVisibleText(ch.Outline) {
			return nil, errors.New("请填写有效的章名和章纲，每章检查上限为 12000 字节")
		}
		id := fmt.Sprint(i + 1)
		positions[id] = i
		blocks[i] = store.Block{ID: id, Text: strings.TrimSpace(ch.Outline)}
	}
	db, err := a.Store.Project(project)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	order, err := store.StoryOrder(tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query("SELECT id,title,substr(outline,-4000) FROM sections ORDER BY sort_key DESC LIMIT 3")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var last string
	var names, texts []string
	for rows.Next() {
		var id, title, outline string
		if err = rows.Scan(&id, &title, &outline); err != nil {
			return nil, err
		}
		if last == "" {
			last = id
		}
		names = append(names, strings.TrimSpace(title))
		texts = append(texts, outline)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	entries, err := store.StorySnapshot(tx, last, "作者")
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	result := []PassageMatch{}
	for _, issue := range memory.NarrativeIssues(entries, order, "", blocks) {
		result = append(result, PassageMatch{Line: positions[issue.Block], Source: issue.Category, Text: issue.Reason})
	}
	existing := len(names)
	for _, ch := range chapters {
		names = append(names, strings.TrimSpace(ch.Title))
		texts = append(texts, ch.Outline)
	}
	// ponytail: 词组相似度与末四字只定位可能重复的写法，情节是否推进由作者判断。
	scores := library.WordScores(texts[existing:], texts)
	endings := make(map[string]string)
	titles := make(map[string]string)
	labels := make([]string, len(names))
	for i, text := range texts {
		n := i - existing
		label := fmt.Sprintf("已选第 %d 章《%s》", n+1, names[i])
		if n < 0 {
			label = fmt.Sprintf("原第 %d 章《%s》", len(order)-i, names[i])
		}
		end := []rune(strings.TrimRightFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) }))
		labels[i] = label
		if n >= 0 {
			start := len(end)
			for start > 0 && !strings.ContainsRune("，。！？；：,.;!?:\n", end[start-1]) {
				start--
			}
			tail := strings.TrimSpace(string(end[start:]))
			if vagueEnding.MatchString(tail) {
				result = append(result, PassageMatch{Line: n, Source: "剧情推进", Text: "“" + tail + "”可以再具体些。人物发现了什么？这会迫使谁改变计划？"})
			}
			if old := titles[names[i]]; old != "" {
				result = append(result, PassageMatch{Line: n, Source: "章名重复", Text: "与" + old + "同名。"})
			}
			best, score := -1, 0.75
			for j, v := range scores[n][:i] {
				if v > score {
					best, score = j, v
				}
			}
			if best >= 0 {
				result = append(result, PassageMatch{Line: n, Source: "情节相似", Text: "与" + labels[best] + "用词相近，请核对本章新增的事件。"})
			}
		}
		titles[names[i]] = label
		if len(end) >= 4 {
			key := string(end[len(end)-4:])
			if old := endings[key]; n >= 0 && old != "" {
				result = append(result, PassageMatch{Line: n, Source: "收尾重复", Text: "与" + old + "都以“" + key + "”收尾，请核对结果是否不同。"})
			}
			endings[key] = label
		}
	}
	return result, nil
}
