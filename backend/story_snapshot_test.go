package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func storyFixture(t *testing.T, n int) (*App, string, []string) {
	t.Helper()
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	p, err := a.CreateProject(Project{Title: "雾港", Mode: "长篇"})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{p.LastID}
	for i := 2; i <= n; i++ {
		c, err := a.SaveSection(p.ID, Section{Title: fmt.Sprintf("第%d章", i)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	return a, p.ID, ids
}

func TestStoryPerspective(t *testing.T) {
	a, p, c := storyFixture(t, 18)
	hero, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	spy, err := a.SaveCharacter(p, StoryEntry{Name: "陆遥", From: c[0], Read: c[0], Known: map[string]string{hero.ID: c[0]}})
	if err != nil {
		t.Fatal(err)
	}
	secret := StoryEntry{Name: "烬门", Kind: "宗门", From: c[12], Read: c[15], Known: map[string]string{hero.ID: c[17]}}
	group, err := a.SaveWorldEntry(p, secret)
	if err != nil {
		t.Fatal(err)
	}
	secret.Name, secret.Left, secret.Right = "归属", spy.ID, group.ID
	if _, err = a.SaveRelation(p, secret); err != nil {
		t.Fatal(err)
	}
	for _, step := range []int{15, 16, 18} {
		for _, who := range []string{"作者", "读者", hero.ID} {
			g, err := a.QueryGraph(p, c[step-1], who, GraphFilter{})
			if err != nil {
				t.Fatal(err)
			}
			buf, _ := json.Marshal(g)
			txt, err := a.storyContext(p, c[step-1], who)
			if err != nil {
				t.Fatal(err)
			}
			want := who == "作者" || who == "读者" && step >= 16 || step >= 18
			if strings.Contains(string(buf), "烬门") != want || strings.Contains(txt, "烬门") != want || (len(g.Edges) == 1) != want {
				t.Fatalf("第%d章 %s 可见性错误 %s / %s", step, who, buf, txt)
			}
		}
	}
	other, err := a.SaveWorldEntry(p, StoryEntry{Name: "水部", Kind: "宗门", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	secret.Right = other.ID
	if _, err = a.SaveRelation(p, secret); err == nil {
		t.Fatal("互斥归属被允许")
	}
}

func TestStoryDraftEvidence(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	ch, err := a.readChapter(p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "沈砚首次登场。"
	ch, err = a.saveChapter(p, c[0], ch.Version, ch.Blocks, newID(), "")
	if err != nil {
		t.Fatal(err)
	}
	hero, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: c[0], Block: ch.Blocks[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := a.GetEvidence(p, c[1], "作者", hero.ID)
	if err != nil || proof.Text != "沈砚首次登场。" || proof.Revision == "" {
		t.Fatal(proof, err)
	}
	second, err := a.SaveCharacter(p, StoryEntry{Name: "砚", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	ev, err := a.SaveEvent(p, StoryEntry{Name: "初遇", From: c[0], People: []string{second.ID}})
	if err != nil {
		t.Fatal(err)
	}
	m, err := a.PreviewMerge(p, c[1], second.ID, hero.ID)
	must(t, err)
	if err = a.MergeCharacters(p, c[1], second.ID, hero.ID, "砚", "行者", m.Token); err != nil {
		t.Fatal(err)
	}
	events, err := a.ListEvents(p, c[1], "作者")
	if err != nil || len(events) != 1 || events[0].ID != ev.ID || events[0].People[0] != hero.ID {
		t.Fatal(events, err)
	}
	u, err := a.PreviewUndoMerge(p, hero.ID)
	must(t, err)
	if u.Name != "砚" || u.Chapter != c[1] {
		t.Fatal(u)
	}
	if err = a.UndoMerge(p, hero.ID, u.Token); err != nil {
		t.Fatal(err)
	}
	events, err = a.ListEvents(p, c[1], "作者")
	if err != nil || events[0].People[0] != second.ID {
		t.Fatal(events, err)
	}
	_, err = a.ArchiveCharacter(p, c[1], second.ID)
	must(t, err)
	early, err := a.GetCharacter(p, c[0], "作者", second.ID)
	must(t, err)
	later, err := a.GetCharacter(p, c[1], "作者", second.ID)
	must(t, err)
	if early.Status != "已确认" || later.Status != "归档" {
		t.Fatal(early, later)
	}
}
