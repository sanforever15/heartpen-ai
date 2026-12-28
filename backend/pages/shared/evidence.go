package shared

import (
	"heartpen-ai/internal/store"
)

func (a *Shared) GetEvidence(p, c, who, id string) (store.StoryEvidence, error) {
	var evidence store.StoryEvidence
	db, err := a.Store.Project(p)
	if err != nil {
		return evidence, err
	}
	tx, err := db.Begin()
	if err != nil {
		return evidence, err
	}
	defer tx.Rollback()
	list, err := store.StorySnapshot(tx, c, who)
	if err != nil {
		return evidence, err
	}
	entry, err := store.StoryFind(list, id)
	if err != nil {
		return evidence, err
	}
	// 单段原文可含其他未披露的秘密。受限视角只读已确认的事实摘录。
	if who != "作者" {
		evidence.Text = entry.Name
		return evidence, nil
	}
	return store.ReadEvidence(tx, entry)
}
