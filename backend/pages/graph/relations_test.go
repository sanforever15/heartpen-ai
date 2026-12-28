package graph_test

import (
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/graph"
	"heartpen-ai/pages/memory"
)

func TestStoryCorrectLearningDate(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	hero, err := a.SaveCharacter(p, store.StoryEntry{Name: "沈砚", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	skill, err := a.SaveWorldEntry(p, store.StoryEntry{Name: "听火诀", From: c[0], Kind: "技能"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.SaveRelation(p, store.StoryEntry{Name: "习得", Left: hero.ID, Right: skill.ID, From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	final := testutil.MemoryFinal(t, a, p, c[1], "沈砚进山。")
	testutil.Must(t, a.SaveSummary(p, memory.StorySummary{Chapter: c[1], Revision: final.RevisionID, Observer: "读者", Text: "沈砚已经习得听火诀。"}))
	e.From = c[2]
	if _, err = a.SaveRelation(p, e); err != nil {
		t.Fatal(err)
	}
	s, err := a.GetSummary(p, c[1], "读者")
	testutil.Must(t, err)
	if !s.Stale || s.Text != "" {
		t.Fatal("提前习得的旧摘要仍生效", s)
	}
	ch, err := creation.LoadChapter(a.Creation, p, c[1])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "沈砚使出听火诀。"
	if _, err = a.SaveDraft(p, c[1], ch.Version, ch.Blocks, store.NewID()); err != nil {
		t.Fatal(err)
	}
	issues, err := a.ReviewMemory(p, c[1], "作者")
	if err != nil || len(issues) != 1 || issues[0].Block != ch.Blocks[0].ID {
		t.Fatal(issues, err)
	}
	g, err := a.QueryGraph(p, c[1], "作者", graph.GraphFilter{})
	if err != nil || len(g.Edges) > 0 {
		t.Fatal("旧习得日期仍在生效", g, err)
	}
}
