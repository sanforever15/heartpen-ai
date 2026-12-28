package main

import (
	"errors"
	"slices"
)

func (a *App) ListClues(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "伏笔")
}

func (a *App) SaveClue(p string, e StoryEntry) (StoryEntry, error) {
	if e.Phase == "" {
		e.Phase = "埋设"
	}
	if !slices.Contains([]string{"埋设", "推进", "回收", "放弃"}, e.Phase) {
		return e, errors.New("请选择有效的伏笔进度")
	}
	return a.saveStory(p, e, "伏笔")
}
