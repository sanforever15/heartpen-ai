package world_test

import (
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
)

func TestWorldImpactStopsAtNextVersion(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 5)
	skill, err := a.SaveWorldEntry(p, store.StoryEntry{Name: "凝潮术", Kind: "技能", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	hero, err := a.SaveCharacter(p, store.StoryEntry{Name: "沈砚", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.SaveRelation(p, store.StoryEntry{Name: "习得", From: c[2], Left: hero.ID, Right: skill.ID}); err != nil {
		t.Fatal(err)
	}
	skill.From, skill.Detail = c[3], "无代价"
	if _, err = a.SaveWorldEntry(p, skill); err != nil {
		t.Fatal(err)
	}
	ch, err := creation.LoadChapter(a.Creation, p, c[1])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "凝潮术失效。"
	if _, err = a.SaveDraft(p, c[1], ch.Version, ch.Blocks, store.NewID()); err != nil {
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
