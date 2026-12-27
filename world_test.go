package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestWorldImpactStopsAtNextVersion(t *testing.T) {
	a, p, c := storyFixture(t, 5)
	skill, err := a.SaveWorldEntry(p, StoryEntry{Name: "凝潮术", Kind: "技能", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	hero, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.SaveRelation(p, StoryEntry{Name: "习得", From: c[2], Left: hero.ID, Right: skill.ID}); err != nil {
		t.Fatal(err)
	}
	skill.From, skill.Detail = c[3], "无代价"
	if _, err = a.SaveWorldEntry(p, skill); err != nil {
		t.Fatal(err)
	}
	ch, err := a.readChapter(p, c[1])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "凝潮术失效。"
	if _, err = a.SaveDraft(p, c[1], ch.Version, ch.Blocks, newID()); err != nil {
		t.Fatal(err)
	}
	skill.From, skill.Name, skill.Detail = c[1], "引潮术", "消耗寿元"
	hits, err := a.PreviewWorldChange(p, skill)
	if err != nil || len(hits) != 2 || hits[0].Chapter != c[1] || hits[0].Block != ch.Blocks[0].ID || !strings.Contains(hits[0].Reason, "凝潮术失效") || hits[1].Chapter != c[2] || !strings.Contains(hits[1].Reason, "沈砚") {
		t.Fatal(hits, err)
	}
	list, err := a.ListWorldEntries(p, c[2], "作者")
	if err != nil || len(list) != 1 || list[0].Name != "凝潮术" {
		t.Fatal(list, err)
	}
	if hits, err = a.PreviewWorldChange(p, list[0]); err != nil || len(hits) != 0 {
		t.Fatal("未修改的设定应无影响", hits, err)
	}
}

func TestWorldPowerConditions(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	one, err := a.SaveWorldEntry(p, StoryEntry{Kind: "技能", Name: "凝潮术", From: c[0], Read: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	two, err := a.SaveWorldEntry(p, StoryEntry{Kind: "技能", Name: "听火诀", From: c[0], Read: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.SaveRelation(p, StoryEntry{Name: "克制", Left: one.ID, Right: two.ID, From: c[0], Detail: "雨中、夜间", Except: "灵符、结界"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ scene, want string }{
		{"大雨倾盆，夜间", "适用"}, {"夜间", "待补充"}, {"夜间晴朗", "条件不符"}, {"雨中夜间有结界", "例外"},
		{"雨中转晴，夜间", "待补充"},
	} {
		res, err := a.CheckPower(p, c[0], "作者", r.ID, tc.scene)
		if err != nil || res.State != tc.want {
			t.Fatal(tc, res, err)
		}
	}
	if _, err = a.CheckPower(p, c[0], "读者", r.ID, "雨中夜间"); err == nil {
		t.Fatal("泄露隐藏关系")
	}
}

func TestWorldGrowthPreservesHistoricalEvidence(t *testing.T) {
	a, p, c := storyFixture(t, 3)
	var hero StoryEntry
	for i, s := range []string{"少年入门。", "师父传功。", "出师下山。"} {
		ch, err := a.readChapter(p, c[i])
		if err != nil {
			t.Fatal(err)
		}
		ch.Blocks[0].Text = s
		if _, err = a.SaveDraft(p, c[i], ch.Version, ch.Blocks, newID()); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			_, err = a.SaveEvent(p, StoryEntry{Name: "传功", People: []string{hero.ID}, From: c[i], To: c[i], Block: ch.Blocks[0].ID})
		} else {
			hero, err = a.SaveCharacter(p, StoryEntry{ID: hero.ID, Name: "沈砚", From: c[i], Read: c[i], Detail: []string{"学徒", "", "侠客"}[i], Block: ch.Blocks[0].ID})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	diff, err := a.CompareCharacter(p, c[0], c[2], "作者", hero.ID)
	if err != nil || len(diff.Changes) != 1 || diff.Changes[0].Before.Detail != "学徒" || diff.Changes[0].After.Detail != "侠客" ||
		diff.Changes[0].Before.Proof.Text != "少年入门。" || diff.Changes[0].After.Proof.Text != "出师下山。" ||
		len(diff.Events) != 1 || diff.Events[0].Name != "传功" || diff.Events[0].Proof.Text != "师父传功。" {
		t.Fatal(diff, err)
	}
	reader, err := a.CompareCharacter(p, c[0], c[2], "读者", hero.ID)
	raw, _ := json.Marshal(reader)
	if err != nil || len(reader.Changes) != 1 || strings.Contains(string(raw), "传功") || strings.Contains(string(raw), "少年入门") {
		t.Fatal(string(raw), err)
	}
	if _, err = a.CompareCharacter(p, c[2], c[0], "作者", hero.ID); err == nil {
		t.Fatal("允许逆序比较")
	}
	hero.Detail += "\n变化原因：受师父所托"
	_, err = a.SaveCharacter(p, hero)
	must(t, err)
	diff, err = a.CompareCharacter(p, c[0], c[2], "作者", hero.ID)
	if err != nil || len(diff.Changes) != 1 || !strings.Contains(diff.Changes[0].Reason, "受师父所托") {
		t.Fatal(diff, err)
	}
}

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
