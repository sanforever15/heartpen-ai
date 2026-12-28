package main

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type StoryFinal struct {
	Chapter   string       `json:"chapter"`
	Version   int          `json:"version"`
	Operation string       `json:"operation"`
	Facts     []StoryEntry `json:"facts"`
}

func (a *App) FinalizeChapter(p string, req StoryFinal) (Chapter, error) {
	var ch Chapter
	db, err := a.project(p)
	if err != nil {
		return ch, err
	}
	tx, err := beginEdit(db)
	if err != nil {
		return ch, err
	}
	defer tx.Rollback()
	if req.Operation == "" {
		return ch, errors.New("缺少定稿操作编号")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return ch, err
	}
	var previous, result string
	err = tx.QueryRow("SELECT request,result FROM story_receipts WHERE operation=?", req.Operation).Scan(&previous, &result)
	if err == nil {
		if previous != string(payload) {
			return ch, errors.New("请重新确认定稿")
		}
		err = json.Unmarshal([]byte(result), &ch)
		return ch, err
	}
	if err != sql.ErrNoRows {
		return ch, err
	}
	if ch, err = chapterRow(tx, req.Chapter); err != nil {
		return ch, err
	}
	ch, err = saveTx(tx, req.Chapter, req.Version, ch.Blocks, newID(), "定稿")
	if err != nil {
		return ch, err
	}
	// 后章补充说明仍可能引用本章的旧定稿。
	if _, err = tx.Exec(`UPDATE story_entries SET stale=1 WHERE body->>'kind'='事实' AND
		(chapter=? OR revision IN (SELECT revision FROM story_finals WHERE chapter=?))`, req.Chapter, req.Chapter); err != nil {
		return ch, err
	}
	for _, fact := range req.Facts {
		entry := StoryEntry{Name: fact.Name, Kind: "事实", Block: fact.Block, From: req.Chapter, Read: fact.Read, Known: fact.Known, Revision: ch.RevisionID}
		if err = writeStory(tx, &entry); err != nil {
			return ch, err
		}
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO story_finals VALUES(?,?,0)", ch.ID, ch.RevisionID); err != nil {
		return ch, err
	}
	if err = invalidateSummaries(tx, ch.ID); err != nil {
		return ch, err
	}
	if _, err = tx.Exec("INSERT INTO story_jobs VALUES(?,'待重建')", ch.RevisionID); err != nil {
		return ch, err
	}
	if err = rebuildStory(tx, ch.ID, ch.RevisionID, ch.Blocks); err != nil {
		return ch, err
	}
	body, err := json.Marshal(ch)
	if err != nil {
		return ch, err
	}
	if _, err = tx.Exec("INSERT INTO story_receipts VALUES(?,?,?)", req.Operation, string(payload), string(body)); err != nil {
		return ch, err
	}
	return ch, tx.Commit()
}
