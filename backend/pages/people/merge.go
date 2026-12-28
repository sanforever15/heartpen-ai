package people

import (
	"database/sql"
	"encoding/json"
	"errors"

	"heartpen-ai/internal/store"
)

type StoryMerge struct {
	Token string           `json:"token"`
	From  store.StoryEntry `json:"from"`
	Into  store.StoryEntry `json:"into"`
	Links int              `json:"links"`
}

func previewStoryMerge(db store.StoryReader, c, src, dst string) (StoryMerge, error) {
	var m StoryMerge
	list, err := store.StorySnapshot(db, c, "作者")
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
	}
	if src == dst || m.From.Kind != "人物" || m.Into.Kind != "人物" {
		return m, errors.New("请选择两个不同人物")
	}
	return m, nil
}

func (a *People) PreviewMerge(p, c, src, dst string) (StoryMerge, error) {
	db, err := a.Store.Project(p)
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
	// 从合并章起，关联版本与两人都生效时才会转移。同一记录跨章只计一次。
	err = tx.QueryRow(`WITH book AS (SELECT max(sort_key) AS end_pos FROM sections), versions AS (
 SELECT e.id, e.body, s.sort_key AS start,
 min(coalesce(last.sort_key, end_pos),
     lead(s.sort_key,1,end_pos+1) OVER (PARTITION BY e.id ORDER BY s.sort_key)-1) AS finish
 FROM book CROSS JOIN story_entries e JOIN sections s ON s.id=e.chapter
 LEFT JOIN sections last ON last.id=e.body->>'to'
)
SELECT count(DISTINCT link.id) FROM versions link
 JOIN versions src ON src.id=?1 JOIN versions dst ON dst.id=?2
 LEFT JOIN versions peer ON peer.id=CASE WHEN link.body->>'left'=?1 THEN link.body->>'right'
                                         WHEN link.body->>'right'=?1 THEN link.body->>'left' END
 WHERE max(link.start,src.start,dst.start,coalesce(peer.start,link.start),(SELECT sort_key FROM sections WHERE id=?3))
       <=min(link.finish,src.finish,dst.finish,coalesce(peer.finish,link.finish))
 AND (link.body->>'left'=?1 OR link.body->>'right'=?1
      OR EXISTS(SELECT 1 FROM json_each(link.body,'$.people') WHERE value=?1))`, src, dst, c).Scan(&m.Links)
	if err != nil {
		return m, err
	}
	m.Token, err = a.Store.Confirmation.Issue(tx, "合并", p, c, src, dst)
	return m, err
}

func (a *People) MergeCharacters(p, c, src, dst, alias, detail, token string) error {
	db, err := a.Store.Project(p)
	if err != nil {
		return err
	}
	tx, err := store.BeginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = a.Store.Confirmation.Consume(tx, token, "合并", p, c, src, dst); err != nil {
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
	raw, err := json.Marshal(store.MergeFields{Alias: alias, Detail: detail})
	if err != nil {
		return err
	}
	prior, err := store.StoryIssues(tx)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO story_merges VALUES(?,?,?,?)", src, dst, c, string(raw)); err != nil {
		return err
	}
	if err = store.CheckStoryChanges(tx, prior); err != nil {
		return err
	}
	if err = store.InvalidateSummaries(tx, c); err != nil {
		return err
	}
	return store.CommitEdit(tx)
}

type UndoMergeImpact struct {
	Token   string `json:"token"`
	Chapter string `json:"chapter"`
	Name    string `json:"name"`
}

func (a *People) PreviewUndoMerge(p, dst string) (impact UndoMergeImpact, err error) {
	db, err := a.Store.Project(p)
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
	impact.Token, err = a.Store.Confirmation.Issue(tx, "撤销合并", p, dst)
	return
}

func (a *People) UndoMerge(p, dst, token string) error {
	db, err := a.Store.Project(p)
	if err != nil {
		return err
	}
	tx, err := store.BeginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = a.Store.Confirmation.Consume(tx, token, "撤销合并", p, dst); err != nil {
		return err
	}
	prior, err := store.StoryIssues(tx)
	if err != nil {
		return err
	}
	var chapter string
	if err = tx.QueryRow("DELETE FROM story_merges WHERE dst=? RETURNING chapter", dst).Scan(&chapter); err != nil {
		return err
	}
	if err = store.CheckStoryChanges(tx, prior); err != nil {
		return err
	}
	if err = store.InvalidateSummaries(tx, chapter); err != nil {
		return err
	}
	return store.CommitEdit(tx)
}
