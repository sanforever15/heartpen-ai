package memory

import (
	"errors"
	"slices"

	"heartpen-ai/internal/store"
)

func (a *Memory) ListClues(p, c, who string) ([]store.StoryEntry, error) {
	return a.Store.StoryList(p, c, who, "伏笔")
}

func (a *Memory) SaveClue(p string, e store.StoryEntry) (store.StoryEntry, error) {
	if e.Phase == "" {
		e.Phase = "埋设"
	}
	if !slices.Contains([]string{"埋设", "推进", "回收", "放弃"}, e.Phase) {
		return e, errors.New("请选择有效的伏笔进度")
	}
	return a.Store.SaveStory(p, e, "伏笔")
}
