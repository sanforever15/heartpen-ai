package graph

import (
	"slices"

	"heartpen-ai/internal/store"
)

type Graph struct {
	Store *store.State
}

type GraphFilter struct {
	Center string   `json:"center"`
	Depth  int      `json:"depth"`
	Layers []string `json:"layers"`
}

type StoryGraph struct {
	Nodes []store.StoryEntry `json:"nodes"`
	Edges []store.StoryEntry `json:"edges"`
}

func (a *Graph) QueryGraph(p, c, who string, f GraphFilter) (StoryGraph, error) {
	g := StoryGraph{Nodes: []store.StoryEntry{}, Edges: []store.StoryEntry{}}
	entries, err := a.Store.StoryList(p, c, who)
	if err != nil {
		return g, err
	}
	nodes := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.Kind == "地图" {
			continue
		}
		if e.Kind == "关系" || e.Kind == "路线" {
			if len(f.Layers) == 0 || slices.Contains(f.Layers, e.Layer) {
				g.Edges = append(g.Edges, e)
			}
		} else {
			nodes[e.ID] = true
			g.Nodes = append(g.Nodes, e)
		}
	}
	// 旧作品可能把底图连入关系，展开邻居和分页前排除缺少端点的边。
	g.Edges = slices.DeleteFunc(g.Edges, func(e store.StoryEntry) bool { return !nodes[e.Left] || !nodes[e.Right] })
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
		g.Nodes = slices.DeleteFunc(g.Nodes, func(e store.StoryEntry) bool { _, ok := focus[e.ID]; return !ok })
		g.Edges = slices.DeleteFunc(g.Edges, func(e store.StoryEntry) bool { _, l := focus[e.Left]; _, r := focus[e.Right]; return !l || !r })
	}
	return g, nil
}

func (a *Graph) GetRelation(p, c, who, id string) (store.StoryEntry, error) {
	list, err := a.Store.StoryList(p, c, who, "关系", "路线")
	if err != nil {
		return store.StoryEntry{}, err
	}
	return store.StoryFind(list, id)
}

func (a *Graph) SaveRelation(p string, e store.StoryEntry) (store.StoryEntry, error) {
	return a.Store.SaveStory(p, e, "关系")
}
