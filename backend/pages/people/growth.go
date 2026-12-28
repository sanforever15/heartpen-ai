package people

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"heartpen-ai/internal/store"
)

func (a *People) CharacterTimeline(p, c, who, id string) ([]store.StoryEntry, error) {
	list, err := a.Store.StoryList(p, c, who)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(e store.StoryEntry) bool {
		return e.ID != id && e.Left != id && e.Right != id && !slices.Contains(e.People, id)
	}), nil
}

type CharacterMoment struct {
	ID     string              `json:"id"`
	Name   string              `json:"name"`
	Detail string              `json:"detail"`
	Status string              `json:"status"`
	Alias  string              `json:"alias"`
	From   string              `json:"from"`
	Proof  store.StoryEvidence `json:"proof"`
}

type CharacterChange struct {
	Before CharacterMoment `json:"before"`
	After  CharacterMoment `json:"after"`
	Reason string          `json:"reason"`
}

type CharacterGrowth struct {
	Changes   []CharacterChange `json:"changes"`
	Events    []CharacterMoment `json:"events"`
	Relations []CharacterMoment `json:"relations"`
}

func (a *People) CompareCharacter(p, from, to, who, id string) (CharacterGrowth, error) {
	diff := CharacterGrowth{Changes: []CharacterChange{}, Events: []CharacterMoment{}}
	diff.Relations = []CharacterMoment{}
	db, err := a.Store.Project(p)
	if err != nil {
		return diff, err
	}
	tx, err := db.Begin()
	if err != nil {
		return diff, err
	}
	defer tx.Rollback()
	order, err := store.StoryOrder(tx)
	if err != nil {
		return diff, err
	}
	if order[from] == 0 || order[from] > order[to] || id == "" {
		return diff, errors.New("请选择人物和先后两个章节")
	}
	moment := func(e store.StoryEntry, names map[string]string) (CharacterMoment, error) {
		m := CharacterMoment{ID: e.ID, Name: e.Name, Detail: e.Detail, Alias: e.Alias, Status: e.Status, From: e.From}
		if e.Left != "" {
			m.Name = names[e.Left] + " " + e.Name + " " + names[e.Right]
			if e.Both {
				m.Name += "（双向）"
			}
		}
		if who == "作者" && e.Revision != "" {
			m.Proof = store.StoryEvidence{Block: e.Block, Revision: e.Revision, Stale: e.Stale}
			err := tx.QueryRow(`SELECT chapter_id,json_extract(b.value,'$.text') FROM revisions r,json_each(r.blocks_json) b
			 WHERE r.id=? AND json_extract(b.value,'$.id')=?`, e.Revision, e.Block).Scan(&m.Proof.Chapter, &m.Proof.Text)
			if err != nil {
				return m, err
			}
		}
		return m, nil
	}
	stages := [2]map[string]CharacterMoment{{}, {}}
	keys := []string{}
	for i, chapter := range []string{from, to} {
		items, err := store.StorySnapshot(tx, chapter, who)
		if err != nil {
			return diff, err
		}
		names := map[string]string{}
		skills := map[string]bool{}
		for _, v := range items {
			names[v.ID] = v.Name
			if v.Left == id && v.Name == "习得" && v.Status == "已确认" && !v.Stale {
				skills[v.Right] = true
			}
		}
		for _, v := range items {
			counter := v.Kind == "关系" && (v.Name == "克制" || v.Layer == "技能克制") && v.Name != "习得" && (skills[v.Left] || skills[v.Right])
			if v.ID != id && v.Left != id && v.Right != id && !counter {
				continue
			}
			if v.ID == id && v.Kind != "人物" {
				return diff, errors.New("请选择人物")
			}
			m, err := moment(v, names)
			if err != nil {
				return diff, err
			}
			if _, seen := stages[0][v.ID]; !seen {
				keys = append(keys, v.ID)
			}
			stages[i][v.ID] = m
		}
	}
	if len(keys) == 0 {
		return diff, errors.New("当前视角无可用人物")
	}
	// 只在事件发生或披露的章节查验可见性，保留期间已经结束的经历。
	rows, err := tx.Query(`SELECT body FROM story_entries e JOIN sections s ON e.chapter=s.id
	 WHERE json_extract(body,'$.kind') IN ('事件','关系') AND s.sort_key<=(SELECT sort_key FROM sections WHERE id=?) ORDER BY s.sort_key,e.rowid`, to)
	if err != nil {
		return diff, err
	}
	defer rows.Close()
	candidates := map[string]bool{}
	for rows.Next() {
		var raw string
		var ev store.StoryEntry
		if err = rows.Scan(&raw); err != nil {
			return diff, err
		}
		if err = json.Unmarshal([]byte(raw), &ev); err != nil {
			return diff, err
		}
		if !slices.Contains(ev.People, id) && ev.Left != id && ev.Right != id {
			continue
		}
		when := ev.From
		disclosed := ev.Known[who]
		if who == "读者" {
			disclosed = ev.Read
		}
		if order[disclosed] > order[when] {
			when = disclosed
		}
		if order[when] > order[from] && order[when] <= order[to] {
			candidates[when] = true
		}
	}
	if err = rows.Err(); err != nil {
		return diff, err
	}
	seen := map[[2]string]bool{}
	for when := range candidates {
		list, err := store.StorySnapshot(tx, when, who)
		// 起止章已经校验，只跳过观察者退场期间的经历。
		if errors.Is(err, store.ErrObserverUnavailable) {
			continue
		}
		if err != nil {
			return diff, err
		}
		names := map[string]string{}
		for _, v := range list {
			names[v.ID] = v.Name
		}
		for _, ev := range list {
			key := [2]string{ev.ID, ev.From}
			relation := ev.Kind == "关系" && (ev.Left == id || ev.Right == id)
			if (!relation && (ev.Kind != "事件" || !slices.Contains(ev.People, id))) || seen[key] || order[ev.From] <= order[from] {
				continue
			}
			m, err := moment(ev, names)
			if err != nil {
				return diff, err
			}
			seen[key] = true
			if relation {
				if ev.To != "" {
					m.Name += fmt.Sprintf("（至第 %d 章）", order[ev.To])
				}
				diff.Relations = append(diff.Relations, m)
				continue
			}
			diff.Events = append(diff.Events, m)
		}
	}
	slices.SortStableFunc(diff.Events, func(a, b CharacterMoment) int { return order[a.From] - order[b.From] })
	slices.SortStableFunc(diff.Relations, func(a, b CharacterMoment) int { return order[a.From] - order[b.From] })
	for _, k := range keys {
		before, after := stages[0][k], stages[1][k]
		if before == after {
			continue
		}
		reason := "记录更新"
		if before.ID == "" {
			reason = "新增可见记录"
		} else if after.ID == "" {
			reason = "已结束或不再可见"
		}
		for _, ev := range diff.Events {
			if ev.Proof.Block != "" && ev.Proof.Block == after.Proof.Block && ev.Proof.Chapter == after.Proof.Chapter {
				reason = "同段事件 · " + ev.Name
				break
			}
			if ev.From == after.From {
				reason = "同章事件 · " + ev.Name
			}
		}
		for line := range strings.SplitSeq(after.Detail, "\n") {
			if _, cause, ok := strings.Cut(line, "变化原因："); ok && strings.TrimSpace(cause) != "" {
				reason = "变化原因 · " + strings.TrimSpace(cause)
				break
			}
		}
		diff.Changes = append(diff.Changes, CharacterChange{before, after, reason})
	}
	return diff, nil
}
