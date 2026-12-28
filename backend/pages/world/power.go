package world

import (
	"errors"
	"slices"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/graph"
	"heartpen-ai/pages/memory"
)

type PowerResult struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
}

func (a *World) CheckPower(p, c, who, id, scene string) (PowerResult, error) {
	if len(scene) > 65536 {
		return PowerResult{}, errors.New("请缩短场景描述")
	}
	g, err := a.Graph.QueryGraph(p, c, who, graph.GraphFilter{})
	if err != nil {
		return PowerResult{}, err
	}
	r, err := store.StoryFind(g.Edges, id)
	if err != nil || r.Kind != "关系" || r.Name != "克制" && r.Layer != "技能克制" || r.Name == "习得" {
		return PowerResult{}, errors.New("当前视角没有该克制规则")
	}
	left, _ := store.StoryFind(g.Nodes, r.Left)
	right, _ := store.StoryFind(g.Nodes, r.Right)
	for _, v := range []store.StoryEntry{left, right, r} {
		if v.Stale || v.Status != "已确认" {
			return PowerResult{"待补充", "设定未确认或证据过期"}, nil
		}
	}
	// ponytail: 仅归一化晴雨，其余条件使用显式关键词；复杂语义留给作者核实。
	terms := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("、，,；;\n", r) })
	}
	for _, word := range terms(r.Except) {
		if t := strings.TrimSpace(word); t != "" && strings.Contains(scene, t) {
			return PowerResult{"例外", t}, nil
		}
	}
	rain, sun := memory.Rainy.MatchString(scene), memory.Sunny.MatchString(scene)
	if strings.Contains(scene, "没下雨") || strings.Contains(scene, "不下雨") {
		rain = false
	}
	missing := []string{}
	for _, word := range terms(r.Detail) {
		t := strings.TrimSpace(word)
		if t == "" {
			continue
		}
		if slices.Contains([]string{"雨中", "雨天", "下雨", "仅在雨中生效", "晴天", "无雨", "仅在晴天生效"}, t) {
			if rain == sun {
				missing = append(missing, t)
			} else if memory.Rainy.MatchString(t) != rain {
				return PowerResult{"条件不符", t}, nil
			}
			continue
		}
		if !strings.Contains(scene, t) {
			missing = append(missing, t)
		}
	}
	if strings.TrimSpace(r.Detail) == "" || len(terms(r.Detail)) == 0 {
		return PowerResult{"待补充", "请设置克制条件"}, nil
	}
	if len(missing) > 0 {
		return PowerResult{"待补充", strings.Join(missing, "、")}, nil
	}
	return PowerResult{"适用", left.Name + " 克制 " + right.Name}, nil
}
