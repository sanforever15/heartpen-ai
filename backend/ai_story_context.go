package main

import (
	"errors"
	"fmt"
	"strings"
)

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
