package graph

import (
	"errors"
	"strings"

	"heartpen-ai/internal/store"
)

type GraphPage struct {
	Choices []GraphChoice      `json:"choices,omitempty"`
	Nodes   []store.StoryEntry `json:"nodes"`
	Edges   []store.StoryEntry `json:"edges"`
	Total   int                `json:"total"`
}

type GraphChoice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Alias string `json:"alias"`
}

func (a *Graph) GraphChoices(p, c, who string) ([]GraphChoice, error) {
	g, err := a.QueryGraph(p, c, who, GraphFilter{})
	if err != nil {
		return nil, err
	}
	return graphOptions(g.Nodes), nil
}

func graphOptions(nodes []store.StoryEntry) []GraphChoice {
	options := make([]GraphChoice, 0, len(nodes))
	for _, n := range nodes {
		options = append(options, GraphChoice{n.ID, n.Name, n.Kind, n.Alias})
	}
	return options
}

func (a *Graph) QueryGraphPage(p, c, who string, f GraphFilter, search string, offset, limit int) (GraphPage, error) {
	page := GraphPage{Nodes: []store.StoryEntry{}, Edges: []store.StoryEntry{}}
	if offset < 0 || limit < 1 || limit > 100 || len(search) > 4096 {
		return page, errors.New("分页范围或搜索词无效")
	}
	g, err := a.QueryGraph(p, c, who, f)
	if err != nil {
		return page, err
	}
	search = strings.TrimSpace(search)
	if offset == 0 && search == "" && f.Center == "" && len(f.Layers) == 0 {
		page.Choices = graphOptions(g.Nodes)
	}
	match := func(e store.StoryEntry) bool {
		return strings.Contains(e.Name, search) || strings.Contains(e.Alias, search) || strings.Contains(e.Detail, search)
	}
	matched, linked, visible := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, n := range g.Nodes {
		matched[n.ID] = match(n)
	}
	// 每条关系和每个独立节点占一项，同页端点只传一次。
	include := func() bool {
		page.Total++
		return page.Total > offset && page.Total-offset <= limit
	}
	for _, r := range g.Edges {
		if !matched[r.Left] && !matched[r.Right] && !match(r) {
			continue
		}
		linked[r.Left], linked[r.Right] = true, true
		if include() {
			page.Edges = append(page.Edges, r)
			visible[r.Left], visible[r.Right] = true, true
		}
	}
	for _, n := range g.Nodes {
		if visible[n.ID] || len(f.Layers) == 0 && !linked[n.ID] && matched[n.ID] && include() {
			page.Nodes = append(page.Nodes, n)
		}
	}
	return page, nil
}
