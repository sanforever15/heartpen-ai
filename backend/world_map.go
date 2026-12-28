package main

import (
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
)

func (a *App) GetMap(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "地点", "路线", "地图")
}

func (a *App) SaveRoute(p string, e StoryEntry) (StoryEntry, error) {
	e.Layer = "背景"
	return a.saveStory(p, e, "路线")
}

func validMap(data string) bool {
	header, body, ok := strings.Cut(data, ",")
	if !ok || len(data) > 8<<20 || (header != "data:image/png;base64" && header != "data:image/jpeg;base64") {
		return false
	}
	_, format, err := image.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(body)))
	return err == nil && header == "data:image/"+format+";base64"
}
func (a *App) SaveMap(p string, e StoryEntry) (StoryEntry, error) {
	if !validMap(e.Detail) {
		return e, errors.New("请选择授权 PNG 或 JPEG 底图")
	}
	return a.saveStory(p, e, "地图")
}
