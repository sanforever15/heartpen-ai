package people

import (
	"heartpen-ai/internal/store"
)

type People struct {
	Store *store.State
}

func (a *People) ListCharacters(p, c, who string) ([]store.StoryEntry, error) {
	return a.Store.StoryList(p, c, who, "人物")
}

func (a *People) GetCharacter(p, c, who, id string) (store.StoryEntry, error) {
	list, err := a.ListCharacters(p, c, who)
	if err != nil {
		return store.StoryEntry{}, err
	}
	return store.StoryFind(list, id)
}

func (a *People) SaveCharacter(p string, e store.StoryEntry) (store.StoryEntry, error) {
	return a.Store.SaveStory(p, e, "人物")
}

func (a *People) ArchiveCharacter(p, c, id string) (store.StoryEntry, error) {
	e, err := a.GetCharacter(p, c, "作者", id)
	if err != nil {
		return e, err
	}
	e.From, e.Status = c, "归档"
	return a.SaveCharacter(p, e)
}
