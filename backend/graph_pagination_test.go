package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestWorldGraphPageFiltersBeforeCounting(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	hero, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: c[0], Read: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		read := c[0]
		if i == 1 {
			read = ""
		}
		b, err := a.SaveCharacter(p, StoryEntry{Name: fmt.Sprintf("师兄%d", i), From: c[0], Read: read})
		if err != nil {
			t.Fatal(err)
		}
		_, err = a.SaveRelation(p, StoryEntry{Name: "同门", Left: hero.ID, Right: b.ID, From: c[0], Read: c[0], Layer: "人际"})
		if err != nil {
			t.Fatal(err)
		}
	}
	g, err := a.QueryGraphPage(p, c[0], "读者", GraphFilter{Center: hero.ID}, "同门", 1, 1)
	raw, _ := json.Marshal(g)
	if err != nil || g.Total != 3 || len(g.Edges) != 1 || len(g.Nodes) != 2 || !strings.Contains(string(raw), "师兄2") || strings.Contains(string(raw), "师兄1") {
		t.Fatal(string(raw), err)
	}
	if _, err = a.QueryGraphPage(p, c[0], "作者", GraphFilter{}, "", -1, 50); err == nil {
		t.Fatal("允许负偏移")
	}
	choices, err := a.GraphChoices(p, c[0], "读者")
	if err != nil || len(choices) != 4 {
		t.Fatal("筛选项泄露未知角色", choices, err)
	}
	g, err = a.QueryGraphPage(p, c[0], "读者", GraphFilter{Layers: []string{"背景"}}, "", 0, 40)
	if err != nil || g.Total != 0 {
		t.Fatal("选定图层不应返回无关人物", g, err)
	}
}

func TestWorldGraphLarge(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	db, err := a.project(p)
	must(t, err)
	_, err = db.Exec(`WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x < 245)
	  INSERT INTO story_entries(id,chapter,body)
	  SELECT 'n'||x,?1,json_object('id','n'||x,'name','弟子'||x,'kind','人物','from',?1,'status','已确认','read',?1) FROM n`, c[0])
	must(t, err)
	g, err := a.QueryGraphPage(p, c[0], "读者", GraphFilter{}, "", 240, 40)
	if err != nil || g.Total != 245 || len(g.Nodes) != 5 || g.Nodes[4].Name != "弟子245" {
		t.Fatal(g, err)
	}
	first, err := a.QueryGraphPage(p, c[0], "读者", GraphFilter{}, "", 0, 100)
	if err != nil || len(first.Nodes) != 100 || len(first.Choices) != 245 || len(g.Choices) != 0 {
		t.Fatal("首次读取应携带全部可见节点选项，翻页不再传递", err)
	}
}
