package memory

import (
	"encoding/json"
	"fmt"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
)

type StoryIssue struct {
	Evidence []store.StoryEvidence `json:"evidence"`
	Entry    string                `json:"entry"`
	Related  []string              `json:"related"`
	Block    string                `json:"block"`
	Text     string                `json:"text"`
	Reason   string                `json:"reason"`
}

// 旧版作品可能已保存互斥归属。只在当前视角能看到的关系内核对。
func affiliationIssues(entries []store.StoryEntry, names map[string]string) []StoryIssue {
	var issues []StoryIssue
	parents := map[string]store.StoryEntry{}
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

func (a *Memory) ReviewMemory(p, c, who string) ([]StoryIssue, error) {
	issues := []StoryIssue{}
	db, err := a.Store.Project(p)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	list, err := store.StorySnapshot(tx, c, who)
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
	ch, err := creation.ChapterRow(tx, c)
	if err != nil {
		return nil, err
	}
	order, err := store.StoryOrder(tx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	type moment struct {
		day            int
		entry, chapter string
		block          store.Block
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
				issue.Evidence = []store.StoryEvidence{{Chapter: c, Block: old.block.ID, Text: old.block.Text}}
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
		var e store.StoryEntry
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
	var routes []store.StoryEntry
	entries := map[string]store.StoryEntry{}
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
	gaps, err := store.KnowledgeGaps(tx, "")
	if err != nil {
		return nil, err
	}
	for _, gap := range gaps {
		if e := entries[gap.Entry]; e.From == gap.From && order[e.From] <= order[c] {
			issues = append(issues, StoryIssue{Entry: e.ID, Related: []string{gap.Person},
				Reason: fmt.Sprintf("《%s》的知情人%s在第 %d 章没有有效档案，请核对人物状态、证据和得知章节", e.Name, entries[gap.Person].Name, gap.Position)})
		}
	}
	if len(routes) > 0 {
		for _, b := range ch.Blocks {
			for _, sentence := range strings.FieldsFunc(b.Text, func(r rune) bool { return strings.ContainsRune("。！？；\n", r) }) {
				if issue, ok := ReviewJourney(sentence, names, routes); ok {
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
				proof, err := store.ReadEvidence(tx, e)
				if err != nil {
					return nil, err
				}
				issues[i].Evidence = append(issues[i].Evidence, proof)
			}
		}
	}
	return issues, nil
}
