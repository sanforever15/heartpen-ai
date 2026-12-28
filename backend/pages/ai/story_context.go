package ai

import (
	"fmt"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/memory"
)

func StoryContext(a *AI, p, c, who string) (string, error) {
	return a.storyText(p, c, who, true)
}

func PriorStoryContext(a *AI, p, c, who string) (string, error) {
	return a.storyText(p, c, who, false)
}

func (a *AI) storyText(p, c, who string, includeCurrent bool) (string, error) {
	text, _, err := a.contextSnapshot(p, c, who, includeCurrent, "")
	return text, err
}

// 设定与相关事实复用同一份可见快照，避免重复读图和混用修订。
func (a *AI) contextSnapshot(p, c, who string, includeCurrent bool, recall string) (string, []store.StoryEntry, error) {
	db, err := a.Store.Project(p)
	if err != nil {
		return "", nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	return readContext(tx, c, who, includeCurrent, recall)
}

func readContext(tx store.StoryReader, c, who string, includeCurrent bool, recall string) (string, []store.StoryEntry, error) {
	entries, err := store.StorySnapshot(tx, c, who)
	if err != nil {
		return "", nil, err
	}
	text, err := memory.SnapshotText(tx, c, who, includeCurrent, entries)
	if err == nil && recall != "" && who == "作者" {
		// ponytail: 先扫描定稿，检索耗时超标后再增加按修订维护的全文索引。
		rows, e := tx.Query(`SELECT s.sort_key,b.key+1,substr(b.value->>'text',max(1,instr(b.value->>'text',?)-80),224)
		FROM sections s JOIN story_finals f ON f.chapter=s.id AND f.stale=0
		JOIN revisions r ON r.id=f.revision AND r.chapter_id=s.id, json_each(r.blocks_json) b
		WHERE s.sort_key<(SELECT sort_key FROM sections WHERE id=?) AND instr(b.value->>'text',?)>0
		ORDER BY s.sort_key DESC,b.key LIMIT 5`, recall, c, recall)
		if e != nil {
			return "", nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var chapter, paragraph int
			var excerpt string
			if e = rows.Scan(&chapter, &paragraph, &excerpt); e != nil {
				return "", nil, e
			}
			text += fmt.Sprintf("前章原文（第%d章第%d段）：%s\n", chapter, paragraph, strings.ReplaceAll(excerpt, "\n", " "))
		}
		err = rows.Err()
	}
	return text, entries, err
}
