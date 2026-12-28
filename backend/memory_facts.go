package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (a *App) SaveFact(p string, e StoryEntry) (StoryEntry, error) {
	if e.ID == "" || e.Block == "" {
		return e, errors.New("请在定稿时确认事实，并保留原文证据")
	}
	return a.saveStory(p, e, "事实")
}

func (a *App) FindFacts(p, c, who, q string) ([]StoryEntry, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 512 {
		return nil, errors.New("请输入不超过 512 字节的检索词")
	}
	visible, err := a.storyList(p, c, who, "事实")
	if err != nil {
		return nil, err
	}
	return rankFacts(visible, q), nil
}

func rankFacts(visible []StoryEntry, q string) []StoryEntry {
	byID := map[string]StoryEntry{}
	var notes []LibraryNote
	for _, fact := range visible {
		if fact.Stale || fact.Status != "已确认" {
			continue
		}
		byID[fact.ID] = fact
		notes = append(notes, LibraryNote{ID: fact.ID, Title: fact.Name, Body: fact.Detail})
	}
	results := []StoryEntry{}
	for _, n := range rankNotes(notes, q) {
		results = append(results, byID[n.ID])
		if len(results) == 5 {
			break
		}
	}
	return results
}

func (a *App) longMemory(p, c, who, query string) (string, string, error) {
	db, err := a.project(p)
	if err != nil {
		return "", "", err
	}
	facts, err := storySnapshot(db, c, who)
	if err != nil {
		return "", "", err
	}
	return relatedFacts(facts, c, query)
}
func relatedFacts(facts []StoryEntry, c, query string) (string, string, error) {
	facts = slices.DeleteFunc(facts, func(e StoryEntry) bool {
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
