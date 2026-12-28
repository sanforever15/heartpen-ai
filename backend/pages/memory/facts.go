package memory

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/library"
)

func (a *Memory) SaveFact(p string, e store.StoryEntry) (store.StoryEntry, error) {
	if e.ID == "" || e.Block == "" {
		return e, errors.New("请在定稿时确认事实，并保留原文证据")
	}
	return a.Store.SaveStory(p, e, "事实")
}

func (a *Memory) FindFacts(p, c, who, q string) ([]store.StoryEntry, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 512 {
		return nil, errors.New("请输入不超过 512 字节的检索词")
	}
	visible, err := a.Store.StoryList(p, c, who, "事实")
	if err != nil {
		return nil, err
	}
	return rankFacts(visible, q), nil
}

func rankFacts(visible []store.StoryEntry, q string) []store.StoryEntry {
	byID := map[string]store.StoryEntry{}
	var notes []library.LibraryNote
	for _, fact := range visible {
		if fact.Stale || fact.Status != "已确认" {
			continue
		}
		byID[fact.ID] = fact
		notes = append(notes, library.LibraryNote{ID: fact.ID, Title: fact.Name, Body: fact.Detail})
	}
	results := []store.StoryEntry{}
	for _, n := range library.RankNotes(notes, q) {
		results = append(results, byID[n.ID])
		if len(results) == 5 {
			break
		}
	}
	return results
}

func LongMemory(a *Memory, p, c, who, query string) (string, string, error) {
	db, err := a.Store.Project(p)
	if err != nil {
		return "", "", err
	}
	facts, err := store.StorySnapshot(db, c, who)
	if err != nil {
		return "", "", err
	}
	return RelatedFacts(facts, c, query)
}

func RelatedFacts(facts []store.StoryEntry, c, query string) (string, string, error) {
	facts = slices.DeleteFunc(facts, func(e store.StoryEntry) bool {
		return e.Kind != "事实" || e.From == c || e.Stale || e.Status != "已确认"
	})
	scope, err := json.Marshal(facts)
	query = strings.TrimSpace(query)
	if err != nil || query == "" {
		return "", string(scope), err
	}
	var text strings.Builder
	for _, fact := range rankFacts(facts, query) {
		fmt.Fprintf(&text, "已确认事实（章节 %s）：%s %s\n", fact.From, fact.Name, fact.Detail)
	}
	return text.String(), string(scope), nil
}
