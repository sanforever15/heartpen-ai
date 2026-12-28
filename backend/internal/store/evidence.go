package store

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

func ReadEvidence(tx *sql.Tx, entry StoryEntry) (StoryEvidence, error) {
	var evidence StoryEvidence
	if entry.Revision == "" {
		return evidence, errors.New("此记录尚未关联原文")
	}
	var raw string
	if err := tx.QueryRow("SELECT chapter_id,blocks_json FROM revisions WHERE id=?", entry.Revision).Scan(&evidence.Chapter, &raw); err != nil {
		return evidence, err
	}
	blocks, err := DecodeBlocks(raw, nil)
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
