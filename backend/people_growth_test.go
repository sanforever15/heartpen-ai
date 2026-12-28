package main

import (
	"encoding/json"
	"strings"
	"testing"
)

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
