package main

import (
	"database/sql"
	"fmt"
	"slices"
)

type GraphFilter struct {
	Center string   `json:"center"`
	Depth  int      `json:"depth"`
	Layers []string `json:"layers"`
}
type StoryGraph struct {
	Nodes []StoryEntry `json:"nodes"`
	Edges []StoryEntry `json:"edges"`
}

func (a *App) QueryGraph(p, c, who string, f GraphFilter) (StoryGraph, error) {
	g := StoryGraph{Nodes: []StoryEntry{}, Edges: []StoryEntry{}}
	entries, err := a.storyList(p, c, who)
	if err != nil {
		return g, err
	}
	for _, e := range entries {
		if e.Kind == "地图" {
			continue
		}
		if e.Kind == "关系" || e.Kind == "路线" {
			if len(f.Layers) == 0 || slices.Contains(f.Layers, e.Layer) {
				g.Edges = append(g.Edges, e)
			}
		} else {
			g.Nodes = append(g.Nodes, e)
		}
	}
	if f.Center != "" {
		focus := map[string]int{f.Center: 0}
		for level := 0; level < min(2, max(1, f.Depth)); level++ {
			for _, e := range g.Edges {
				for _, v := range [][2]string{{e.Left, e.Right}, {e.Right, e.Left}} {
					d, ok := focus[v[0]]
					_, seen := focus[v[1]]
					if ok && d == level && !seen {
						focus[v[1]] = level + 1
					}
				}
			}
		}
		g.Nodes = slices.DeleteFunc(g.Nodes, func(e StoryEntry) bool { _, ok := focus[e.ID]; return !ok })
		g.Edges = slices.DeleteFunc(g.Edges, func(e StoryEntry) bool { _, l := focus[e.Left]; _, r := focus[e.Right]; return !l || !r })
	}
	return g, nil
}

func (a *App) GetRelation(p, c, who, id string) (StoryEntry, error) {
	list, err := a.storyList(p, c, who, "关系", "路线")
	if err != nil {
		return StoryEntry{}, err
	}
	return storyFind(list, id)
}

func (a *App) SaveRelation(p string, e StoryEntry) (StoryEntry, error) {
	return a.saveStory(p, e, "关系")
}

func collectEdgeIssues(tx *sql.Tx, issues map[string]error) error {
	// 关系、端点和合并开始生效，或合并一方退场，都可能改变已有关系的指向。
	rows, err := tx.Query(`WITH edges AS (
		SELECT chapter,body->>'left' AS l,body->>'right' AS r FROM story_entries WHERE body->>'kind' IN ('关系','路线')
	), people AS (SELECT src AS id FROM story_merges UNION SELECT dst FROM story_merges),
	points AS (
		SELECT chapter FROM edges UNION SELECT chapter FROM story_merges
		UNION SELECT chapter FROM story_entries WHERE id IN (SELECT l FROM edges UNION SELECT r FROM edges UNION SELECT id FROM people)
		UNION SELECT n.id FROM story_entries e JOIN sections s ON s.id=e.body->>'to'
			JOIN sections n ON n.sort_key=s.sort_key+1 WHERE e.id IN people
	)
	SELECT s.id,s.sort_key FROM sections s JOIN points p ON p.chapter=s.id WHERE EXISTS(SELECT 1 FROM edges)`)
	if err != nil {
		return err
	}
	chapters := map[string]int{}
	for rows.Next() {
		var c string
		var pos int
		if err = rows.Scan(&c, &pos); err != nil {
			rows.Close()
			return err
		}
		chapters[c] = pos
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for c, pos := range chapters {
		all, err := storySnapshot(tx, c, "作者")
		if err != nil {
			return err
		}
		parents := map[string]string{}
		seen := map[[3]string]string{}
		for _, e := range all {
			if e.Left == "" || e.Status != "已确认" || e.Stale {
				continue
			}
			report := func(reason, other string) {
				key := fmt.Sprintf("%q", []string{reason, c, e.ID, e.Left, e.Right, other})
				issues[key] = fmt.Errorf("第 %d 章%s", pos, reason)
			}
			other := seen[[3]string{e.Left, e.Name, e.Right}]
			if e.Both && other == "" {
				other = seen[[3]string{e.Right, e.Name, e.Left}]
			}
			if other != "" || e.Left == e.Right {
				report("存在重复关系或自身指向", other)
				continue
			}
			seen[[3]string{e.Left, e.Name, e.Right}] = e.ID
			if e.Both {
				seen[[3]string{e.Right, e.Name, e.Left}] = e.ID
			}
			if e.Name == "归属" || e.Name == "隶属" {
				if parents[e.Left] != "" {
					report("已有归属，请编辑原关系或设置结束章节", parents[e.Left])
					continue
				}
				parents[e.Left] = e.Right
				for p := e.Right; p != ""; p = parents[p] {
					if p == e.Left {
						report("禁止循环隶属", p)
						delete(parents, e.Left)
						break
					}
				}
			}
		}
	}
	return nil
}
