package main

import (
	"database/sql"
	"errors"
)

type StoryEvidence struct {
	Chapter  string `json:"chapter"`
	Revision string `json:"revision"`
	Block    string `json:"block"`
	Text     string `json:"text"`
	Stale    bool   `json:"stale"`
}

func (a *App) GetEvidence(p, c, who, id string) (StoryEvidence, error) {
	var evidence StoryEvidence
	db, err := a.project(p)
	if err != nil {
		return evidence, err
	}
	tx, err := db.Begin()
	if err != nil {
		return evidence, err
	}
	defer tx.Rollback()
	list, err := storySnapshot(tx, c, who)
	if err != nil {
		return evidence, err
	}
	entry, err := storyFind(list, id)
	if err != nil {
		return evidence, err
	}
	// 单段原文可含其他未披露的秘密。受限视角只读已确认的事实摘录。
	if who != "作者" {
		evidence.Text = entry.Name
		return evidence, nil
	}
	return storyEvidence(tx, entry)
}

func storyEvidence(tx *sql.Tx, entry StoryEntry) (StoryEvidence, error) {
	var evidence StoryEvidence
	if entry.Revision == "" {
		return evidence, errors.New("此记录尚未关联原文")
	}
	var raw string
	if err := tx.QueryRow("SELECT chapter_id,blocks_json FROM revisions WHERE id=?", entry.Revision).Scan(&evidence.Chapter, &raw); err != nil {
		return evidence, err
	}
	blocks, err := decodeBlocks(raw, nil)
	if err != nil {
		return evidence, err
	}
	evidence.Block, evidence.Revision, evidence.Stale = entry.Block, entry.Revision, entry.Stale
	for _, b := range blocks {
		if b.ID == entry.Block {
			evidence.Text = b.Text
			return evidence, nil
		}
	}
	return evidence, errors.New("找不到来源段落，请重新绑定")
}
