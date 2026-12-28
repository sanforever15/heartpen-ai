package world

import (
	"heartpen-ai/internal/store"
)

func (a *World) ListEvents(p, c, who string) ([]store.StoryEntry, error) {
	return a.Store.StoryList(p, c, who, "事件")
}

func (a *World) SaveEvent(p string, e store.StoryEntry) (store.StoryEntry, error) {
	return a.Store.SaveStory(p, e, "事件")
}
