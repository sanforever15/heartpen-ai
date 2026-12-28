package main

func (a *App) ListCharacters(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "人物")
}

func (a *App) GetCharacter(p, c, who, id string) (StoryEntry, error) {
	list, err := a.ListCharacters(p, c, who)
	if err != nil {
		return StoryEntry{}, err
	}
	return storyFind(list, id)
}

func (a *App) SaveCharacter(p string, e StoryEntry) (StoryEntry, error) {
	return a.saveStory(p, e, "人物")
}

func (a *App) ArchiveCharacter(p, c, id string) (StoryEntry, error) {
	e, err := a.GetCharacter(p, c, "作者", id)
	if err != nil {
		return e, err
	}
	e.From, e.Status = c, "归档"
	return a.SaveCharacter(p, e)
}
