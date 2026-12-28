package world

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/graph"
)

type World struct {
	Store *store.State
	Graph *graph.Graph
}

func (a *World) ListWorldEntries(p, c, who string) ([]store.StoryEntry, error) {
	return a.Store.StoryList(p, c, who, "国家", "宗门", "地点", "规则", "技能", "境界")
}

func (a *World) SaveWorldEntry(p string, e store.StoryEntry) (store.StoryEntry, error) {
	if !slices.Contains([]string{"国家", "宗门", "地点", "规则", "技能", "境界"}, e.Kind) {
		return e, errors.New("请选择设定类型")
	}
	return a.Store.SaveStory(p, e, e.Kind)
}

type WorldImpact struct {
	Chapter string `json:"chapter"`
	Reason  string `json:"reason"`
	Block   string `json:"block"`
}

func (a *World) PreviewWorldChange(p string, e store.StoryEntry) ([]WorldImpact, error) {
	if !slices.Contains([]string{"国家", "宗门", "地点", "规则", "技能", "境界", "关系", "路线"}, e.Kind) {
		return nil, errors.New("请选择设定或关系")
	}
	db, err := a.Store.Project(p)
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
	entries, err := store.StorySnapshot(tx, e.From, "作者")
	if err != nil {
		return nil, err
	}
	old, _ := store.StoryFind(entries, e.ID)
	if reflect.DeepEqual(old, e) {
		return []WorldImpact{}, nil
	}
	// 在回滚事务里走真实的保存校验，预览不会改变原有版本或证据。
	if err = store.WriteStory(tx, &e); err != nil {
		return nil, err
	}
	start, end := order[e.From], len(order)
	if e.To != "" {
		end = order[e.To]
	}
	if old.ID != "" {
		// 缩短有效期同样会影响原来生效的章节。
		if old.To == "" {
			end = len(order)
		} else {
			end = max(end, order[old.To])
		}
		if e.Name == "习得" && e.Kind == "关系" {
			start = min(start, order[old.From])
		}
	}
	var next string
	err = tx.QueryRow(`SELECT coalesce((SELECT chapter FROM story_entries JOIN sections s ON s.id=chapter
	 WHERE story_entries.id=? AND s.sort_key>(SELECT sort_key FROM sections WHERE id=?) ORDER BY s.sort_key LIMIT 1),'')`, e.ID, e.From).Scan(&next)
	if err != nil {
		return nil, err
	}
	if next != "" {
		end = min(end, order[next]-1)
	}
	// 按章节增量读取名称和关系，避免逐章重建整张图。
	rows, err := tx.Query(`SELECT chapter,id,json_extract(body,'$.name'),coalesce(json_extract(body,'$.left'),''),coalesce(json_extract(body,'$.right'),''),coalesce(json_extract(body,'$.to'),'')
	 FROM story_entries ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	updates := map[string][]store.StoryEntry{}
	for rows.Next() {
		var v store.StoryEntry
		if err = rows.Scan(&v.From, &v.ID, &v.Name, &v.Left, &v.Right, &v.To); err != nil {
			return nil, err
		}
		updates[v.From] = append(updates[v.From], v)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows, err = tx.Query("SELECT id,blocks_json,words FROM sections JOIN drafts ON chapter_id=id ORDER BY sort_key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]string{}
	links := map[string]store.StoryEntry{}
	out := []WorldImpact{}
	for rows.Next() {
		var c, raw string
		var words int
		if err = rows.Scan(&c, &raw, &words); err != nil {
			return nil, err
		}
		if order[c] > end {
			break
		}
		for _, v := range updates[c] {
			names[v.ID] = v.Name
			if v.Left == e.ID || v.Right == e.ID || v.ID == e.ID && v.Left != "" {
				links[v.ID] = v
			} else {
				delete(links, v.ID)
			}
		}
		if order[c] < start {
			continue
		}
		blocks, err := store.DecodeBlocks(raw, &words)
		if err != nil {
			return nil, err
		}
		hit := WorldImpact{Chapter: c}
		var reasons []string
		for _, b := range blocks {
			found := strings.Contains(b.Text, e.Name) || old.Name != "" && strings.Contains(b.Text, old.Name)
			if e.Left != "" {
				found = strings.Contains(b.Text, names[e.Left]) && strings.Contains(b.Text, names[e.Right])
			}
			if found {
				hit.Block = b.ID
				reasons = append(reasons, fmt.Sprintf("正文提及 · %.100s", b.Text))
				break
			}
		}
		for _, r := range links {
			if r.To == "" || order[r.To] >= order[c] {
				reasons = append(reasons, names[r.Left]+" "+r.Name+" "+names[r.Right])
			}
		}
		if len(reasons) == 0 {
			reasons = append(reasons, "生效范围变化")
		}
		slices.Sort(reasons)
		hit.Reason = strings.Join(reasons, " · ")
		out = append(out, hit)
	}
	return out, rows.Err()
}
