package people_test

import (
	"encoding/json"
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
)

func TestGrowthObserverGap(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	eye, err := a.SaveCharacter(p, store.StoryEntry{Name: "行者", From: c[0], To: c[0]})
	testutil.Must(t, err)
	eye.From, eye.To = c[2], ""
	_, err = a.SaveCharacter(p, eye)
	testutil.Must(t, err)
	hero, err := a.SaveCharacter(p, store.StoryEntry{Name: "船长", From: c[0], Known: map[string]string{eye.ID: c[0]}})
	testutil.Must(t, err)
	hero.From, hero.Detail = c[2], "学会航海"
	_, err = a.SaveCharacter(p, hero)
	testutil.Must(t, err)
	for _, event := range []store.StoryEntry{
		{Name: "密会", From: c[1], People: []string{hero.ID}},
		{Name: "启航", From: c[2], People: []string{hero.ID}, Known: map[string]string{eye.ID: c[2]}},
	} {
		_, err = a.SaveEvent(p, event)
		testutil.Must(t, err)
	}
	g, err := a.CompareCharacter(p, c[0], c[2], eye.ID, hero.ID)
	testutil.Must(t, err)
	if len(g.Changes) != 1 || g.Changes[0].After.Detail != hero.Detail || len(g.Events) != 1 || g.Events[0].Name != "启航" {
		t.Fatal(g)
	}
	g, err = a.CompareCharacter(p, c[0], c[2], "作者", hero.ID)
	testutil.Must(t, err)
	if len(g.Events) != 2 {
		t.Fatal("作者缺失经历", g)
	}
	if _, err = a.CompareCharacter(p, c[1], c[2], eye.ID, hero.ID); err == nil {
		t.Fatal("起点观察者无效时不应允许对比")
	}
}

func TestWorldGrowthPreservesHistoricalEvidence(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	var hero store.StoryEntry
	for i, s := range []string{"少年入门。", "师父传功。", "出师下山。"} {
		ch, err := creation.LoadChapter(a.Creation, p, c[i])
		if err != nil {
			t.Fatal(err)
		}
		ch.Blocks[0].Text = s
		if _, err = a.SaveDraft(p, c[i], ch.Version, ch.Blocks, store.NewID()); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			_, err = a.SaveEvent(p, store.StoryEntry{Name: "传功", People: []string{hero.ID}, From: c[i], To: c[i], Block: ch.Blocks[0].ID})
		} else {
			hero, err = a.SaveCharacter(p, store.StoryEntry{ID: hero.ID, Name: "沈砚", From: c[i], Read: c[i], Detail: []string{"学徒", "", "侠客"}[i], Block: ch.Blocks[0].ID})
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
	testutil.Must(t, err)
	diff, err = a.CompareCharacter(p, c[0], c[2], "作者", hero.ID)
	if err != nil || len(diff.Changes) != 1 || !strings.Contains(diff.Changes[0].Reason, "受师父所托") {
		t.Fatal(diff, err)
	}
}
