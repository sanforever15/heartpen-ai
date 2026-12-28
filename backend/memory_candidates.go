package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

type StoryCandidate struct {
	Evidence    []StoryEvidence `json:"evidence"`
	ID          string          `json:"id"`
	Text        string          `json:"text"`
	Stamp       string          `json:"stamp"`
	Destination string          `json:"destination"`
}

var storyQuote = regexp.MustCompile(`第\s*([0-9]+)\s*段[ ：:]*[「“]([^」”\n]+)[」”]`)

// 列表与采纳复用同一条查询，版本变动、取消与未完成的回复不能成为依据。
func storyCandidates(db storyReader, p, c, task, id string) ([]StoryCandidate, error) {
	entries, err := storySnapshot(db, c, "作者")
	if err != nil {
		return nil, err
	}
	prior, err := snapshotText(db, c, "作者", false, entries)
	if err != nil {
		return nil, err
	}
	_, facts, err := relatedFacts(entries, c, "")
	if err != nil {
		return nil, err
	}
	current := contextScope(prior, facts, map[string]string{})
	legacy := contextScope(prior, facts, nil)
	rows, err := db.Query(`SELECT r.id,json_extract(r.data,'$.text'),coalesce(json_extract(r.data,'$.stamp'),''),coalesce(json_extract(r.data,'$.destination'),'')
 FROM ai_runs r JOIN drafts d ON d.chapter_id=r.chapter
 LEFT JOIN story_finals f ON f.chapter=r.chapter AND f.stale=0
 WHERE r.chapter=? AND json_extract(r.data,'$.request.projectId')=? AND json_extract(r.data,'$.request.chapterId')=r.chapter
 AND json_extract(r.data,'$.id')=r.id AND json_extract(r.data,'$.request.version')=d.version
 AND json_extract(r.data,'$.request.observer')='作者' AND json_extract(r.data,'$.status')='completed'
 AND json_extract(r.data,'$.request.task')=? AND (?='一致性检查' OR f.revision IS NOT NULL)
 AND json_extract(r.data,'$.scope') IN (?,?)
 AND trim(json_extract(r.data,'$.text'))<>'' AND (?='' OR r.id=?) ORDER BY r.rowid DESC LIMIT 20`, c, p, task, task, current, legacy, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []StoryCandidate{}
	for rows.Next() {
		var v StoryCandidate
		if err = rows.Scan(&v.ID, &v.Text, &v.Stamp, &v.Destination); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func (a *App) StoryCandidates(p, c, who, task string) ([]StoryCandidate, error) {
	if who != "作者" || task != "前情摘要" && task != "一致性检查" {
		return nil, errors.New("请在作者视角查看本章记忆候选")
	}
	db, err := a.runDB(p)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	list, err := storyCandidates(tx, p, c, task, "")
	if err != nil || len(list) == 0 {
		return list, err
	}
	ch, err := chapterRow(tx, c)
	if err != nil {
		return nil, err
	}
	for i, r := range list {
		for _, m := range storyQuote.FindAllStringSubmatch(r.Text, 100) {
			n, err := strconv.Atoi(m[1])
			if err == nil && n > 0 && n <= len(ch.Blocks) && strings.TrimSpace(m[2]) != "" && strings.Contains(ch.Blocks[n-1].Text, m[2]) {
				list[i].Evidence = append(list[i].Evidence, StoryEvidence{Chapter: c, Block: ch.Blocks[n-1].ID, Text: m[2]})
			}
		}
	}
	return list, nil
}
