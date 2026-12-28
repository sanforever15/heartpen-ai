package main

func (a *App) ListEvents(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "事件")
}

func (a *App) SaveEvent(p string, e StoryEntry) (StoryEntry, error) {
	return a.saveStory(p, e, "事件")
}
