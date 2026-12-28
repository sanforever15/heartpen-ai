package testutil

import (
	"fmt"
	"testing"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/memory"
)

func Must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func AffiliationFixture(t *testing.T) (*desktop.App, string, []string) {
	t.Helper()
	a, p, c := StoryFixture(t, 3)
	person, err := a.SaveCharacter(p, store.StoryEntry{Name: "顾", From: c[0], Read: c[0]})
	Must(t, err)
	for i, name := range []string{"甲门", "乙门"} {
		sect, err := a.SaveWorldEntry(p, store.StoryEntry{Kind: "宗门", Name: name, From: c[0], Read: c[0]})
		Must(t, err)
		r := store.StoryEntry{Left: person.ID, Right: sect.ID, Name: "归属", Layer: "势力", Read: c[0], From: c[0], To: c[1]}
		if i == 1 {
			r.From = c[2]
			r.To = ""
		}
		_, err = a.SaveRelation(p, r)
		Must(t, err)
	}
	return a, p, c
}

func RevokeForTest(a *desktop.App, book, source, rev string) error {
	impact, err := a.PreviewRevokeGrant(book, source, rev)
	if err != nil {
		return err
	}
	return a.RevokeGrant(book, source, rev, impact.Token)
}

func SaveAuthorSummary(t *testing.T, a *desktop.App, p, chapter, text string, locked bool) {
	t.Helper()
	s, err := a.GetSummary(p, chapter, "作者")
	Must(t, err)
	s.Text, s.ConfirmLocked, s.Locked, s.Revision = text, s.Locked, locked, s.Current
	Must(t, a.SaveSummary(p, s))
}

func MemoryFinal(t *testing.T, a *desktop.App, p, id, text string, facts ...store.StoryEntry) creation.Chapter {
	t.Helper()
	b := store.Block{ID: store.NewID(), Text: text}
	ch, err := a.SaveDraft(p, id, 0, []store.Block{b}, store.NewID())
	Must(t, err)
	for i := range facts {
		facts[i].Block = b.ID
	}
	ch, err = a.FinalizeChapter(p, memory.StoryFinal{Chapter: id, Version: ch.Version, Facts: facts, Operation: store.NewID()})
	Must(t, err)
	return ch
}

func StoryFixture(t *testing.T, n int) (*desktop.App, string, []string) {
	t.Helper()
	a, err := desktop.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { desktop.Close(a) })
	p, err := a.CreateProject(creation.Project{Title: "雾港", Mode: "长篇"})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{p.LastID}
	for i := 2; i <= n; i++ {
		c, err := a.SaveSection(p.ID, creation.Section{Title: fmt.Sprintf("第%d章", i)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	return a, p.ID, ids
}
