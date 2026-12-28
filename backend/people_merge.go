package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

type mergeFields struct {
	Alias  string `json:"alias"`
	Detail string `json:"detail"`
}

type mergeProfile struct {
	mergeFields
	Versions map[string]mergeFields `json:"versions,omitempty"`
}

type StoryMerge struct {
	Token string     `json:"token"`
	From  StoryEntry `json:"from"`
	Into  StoryEntry `json:"into"`
	Links int        `json:"links"`
}

func previewStoryMerge(db storyReader, c, src, dst string) (StoryMerge, error) {
	var m StoryMerge
	list, err := storySnapshot(db, c, "作者")
	if err != nil {
		return m, err
	}
	for _, e := range list {
		if e.ID == src {
			m.From = e
		}
		if e.ID == dst {
			m.Into = e
		}
		if e.Left == src || e.Right == src || slices.Contains(e.People, src) {
			m.Links++
		}
	}
	if src == dst || m.From.Kind != "人物" || m.Into.Kind != "人物" {
		return m, errors.New("请选择两个不同人物")
	}
	return m, nil
}
func (a *App) PreviewMerge(p, c, src, dst string) (StoryMerge, error) {
	db, err := a.project(p)
	if err != nil {
		return StoryMerge{}, err
	}
	tx, err := db.Begin()
	if err != nil {
		return StoryMerge{}, err
	}
	defer tx.Rollback()
	m, err := previewStoryMerge(tx, c, src, dst)
	if err != nil {
		return m, err
	}
	m.Token, err = a.confirmation.issue(tx, "合并", p, c, src, dst)
	return m, err
}
func (a *App) MergeCharacters(p, c, src, dst, alias, detail, token string) error {
	db, err := a.project(p)
	if err != nil {
		return err
	}
	tx, err := beginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = a.confirmation.consume(tx, token, "合并", p, c, src, dst); err != nil {
		return err
	}
	if _, err := previewStoryMerge(tx, c, src, dst); err != nil {
		return err
	}
	var n int
	if err = tx.QueryRow("SELECT count(*) FROM story_merges WHERE src IN (?,?) OR dst IN (?,?)", src, dst, src, dst).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return errors.New("请先撤销涉及这两人的合并")
	}
	raw, err := json.Marshal(mergeFields{alias, detail})
	if err != nil {
		return err
	}
	prior, err := storyIssues(tx)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO story_merges VALUES(?,?,?,?)", src, dst, c, string(raw)); err != nil {
		return err
	}
	if err = checkStoryChanges(tx, prior); err != nil {
		return err
	}
	if err = invalidateSummaries(tx, c); err != nil {
		return err
	}
	return tx.Commit()
}

type UndoMergeImpact struct {
	Token   string `json:"token"`
	Chapter string `json:"chapter"`
	Name    string `json:"name"`
}

func (a *App) PreviewUndoMerge(p, dst string) (impact UndoMergeImpact, err error) {
	db, err := a.project(p)
	if err != nil {
		return
	}
	tx, err := db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	// 旧版可能把合并章移到登场前。此时取首次登场的姓名，仍允许作者撤销。
	err = tx.QueryRow(`SELECT m.chapter,json_extract(e.body,'$.name') FROM story_merges m
	JOIN story_entries e ON e.id=m.src JOIN sections s ON s.id=e.chapter
	JOIN sections start ON start.id=m.chapter WHERE m.dst=?
	ORDER BY CASE WHEN s.sort_key<=start.sort_key THEN s.sort_key END DESC,s.sort_key LIMIT 1`, dst).Scan(&impact.Chapter, &impact.Name)
	if err == sql.ErrNoRows {
		return impact, errors.New("此人物没有合并记录")
	}
	if err != nil {
		return
	}
	impact.Token, err = a.confirmation.issue(tx, "撤销合并", p, dst)
	return
}
func (a *App) UndoMerge(p, dst, token string) error {
	db, err := a.project(p)
	if err != nil {
		return err
	}
	tx, err := beginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = a.confirmation.consume(tx, token, "撤销合并", p, dst); err != nil {
		return err
	}
	prior, err := storyIssues(tx)
	if err != nil {
		return err
	}
	var chapter string
	if err = tx.QueryRow("DELETE FROM story_merges WHERE dst=? RETURNING chapter", dst).Scan(&chapter); err != nil {
		return err
	}
	if err = checkStoryChanges(tx, prior); err != nil {
		return err
	}
	if err = invalidateSummaries(tx, chapter); err != nil {
		return err
	}
	return tx.Commit()
}
