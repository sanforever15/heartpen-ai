package world

import (
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"heartpen-ai/internal/store"
)

func (a *World) GetMap(p, c, who string) ([]store.StoryEntry, error) {
	return a.Store.StoryList(p, c, who, "地点", "路线", "地图")
}

func (a *World) SaveRoute(p string, e store.StoryEntry) (store.StoryEntry, error) {
	e.Layer = "背景"
	return a.Store.SaveStory(p, e, "路线")
}

func ValidMap(data string) bool {
	header, body, ok := strings.Cut(data, ",")
	if !ok || len(data) > 8<<20 || (header != "data:image/png;base64" && header != "data:image/jpeg;base64") {
		return false
	}
	_, format, err := image.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(body)))
	return err == nil && header == "data:image/"+format+";base64"
}

func (a *World) SaveMap(p string, e store.StoryEntry) (store.StoryEntry, error) {
	if !ValidMap(e.Detail) {
		return e, errors.New("请选择授权 PNG 或 JPEG 底图")
	}
	return a.Store.SaveStory(p, e, "地图")
}
