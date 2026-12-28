package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// 设定、人物、关系和伏笔均按章节保存版本。章节顺序以当前目录为准。
const storySchema = `
CREATE TABLE IF NOT EXISTS story_entries(
 id TEXT NOT NULL,chapter TEXT NOT NULL REFERENCES sections(id),body TEXT NOT NULL,
 revision TEXT REFERENCES revisions(id),stale INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(id,chapter));
CREATE TABLE IF NOT EXISTS story_merges(
 src TEXT PRIMARY KEY,dst TEXT NOT NULL,chapter TEXT NOT NULL REFERENCES sections(id),body TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS story_finals(
 chapter TEXT PRIMARY KEY REFERENCES sections(id),revision TEXT NOT NULL REFERENCES revisions(id),stale INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS story_receipts(operation TEXT PRIMARY KEY,request TEXT NOT NULL,result TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS summaries(
 chapter TEXT NOT NULL REFERENCES sections(id),observer TEXT NOT NULL,revision TEXT NOT NULL REFERENCES revisions(id),
 body TEXT NOT NULL,locked INTEGER NOT NULL,stale INTEGER NOT NULL DEFAULT 0,updated TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,PRIMARY KEY(chapter,observer));
CREATE TABLE IF NOT EXISTS story_jobs(revision TEXT PRIMARY KEY REFERENCES revisions(id),state TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS story_dependencies(
 revision TEXT NOT NULL REFERENCES revisions(id),chapter TEXT NOT NULL,observer TEXT NOT NULL,
 PRIMARY KEY(revision,chapter,observer),FOREIGN KEY(chapter,observer) REFERENCES summaries(chapter,observer) ON DELETE CASCADE) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS summary_sources ON story_dependencies(chapter,observer);
CREATE VIEW IF NOT EXISTS summary_sources_now AS
 SELECT f.revision,m.chapter,m.observer FROM story_finals f JOIN sections src ON src.id=f.chapter
 JOIN sections dst ON src.sort_key<dst.sort_key JOIN summaries m ON m.chapter=dst.id WHERE f.stale=0;
CREATE TRIGGER IF NOT EXISTS summary_saved AFTER INSERT ON summaries BEGIN
 INSERT INTO story_dependencies SELECT * FROM summary_sources_now WHERE chapter=NEW.chapter AND observer=NEW.observer;
END;
CREATE TRIGGER IF NOT EXISTS summary_changed AFTER UPDATE OF stale ON summaries WHEN NEW.stale=1 AND OLD.stale=0 AND NEW.observer='作者' BEGIN
 UPDATE story_jobs SET state=CASE WHEN NEW.locked THEN '待核对' ELSE '待重建' END WHERE revision=NEW.revision;
END;
CREATE TRIGGER IF NOT EXISTS story_changed AFTER UPDATE OF blocks_json ON drafts WHEN OLD.blocks_json<>NEW.blocks_json BEGIN
 UPDATE story_entries SET stale=1 WHERE revision IN(SELECT id FROM revisions WHERE chapter_id=NEW.chapter_id);
 UPDATE summaries SET stale=1 WHERE (chapter,observer) IN(
 SELECT d.chapter,d.observer FROM story_dependencies d JOIN story_finals f ON f.revision=d.revision WHERE f.chapter=NEW.chapter_id);
 UPDATE story_finals SET stale=1 WHERE chapter=NEW.chapter_id;
 UPDATE summaries SET stale=1 WHERE chapter=NEW.chapter_id;
 UPDATE story_jobs SET state='过期' WHERE revision IN(SELECT id FROM revisions WHERE chapter_id=NEW.chapter_id);
END;
CREATE TRIGGER IF NOT EXISTS story_reordered AFTER UPDATE OF sort_key ON sections WHEN OLD.sort_key<>NEW.sort_key BEGIN
 UPDATE summaries SET stale=1 WHERE chapter IN(SELECT id FROM sections WHERE sort_key>=min(OLD.sort_key,NEW.sort_key));
 UPDATE story_entries SET stale=1 WHERE revision IS NOT NULL AND
 (SELECT s.sort_key FROM revisions r JOIN sections s ON s.id=r.chapter_id WHERE r.id=story_entries.revision) >
 (SELECT sort_key FROM sections WHERE id=story_entries.chapter);
END;
CREATE TRIGGER IF NOT EXISTS story_disclosure AFTER UPDATE OF body ON story_entries WHEN OLD.body<>NEW.body BEGIN
 UPDATE summaries SET stale=1 WHERE chapter IN(SELECT id FROM sections WHERE sort_key>=(SELECT sort_key FROM sections WHERE id=NEW.chapter));
END;
`

type StoryEntry struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Kind     string            `json:"kind"`
	Detail   string            `json:"detail"`
	Alias    string            `json:"alias"`
	Status   string            `json:"status"`
	From     string            `json:"from"`
	To       string            `json:"to"`
	Read     string            `json:"read"`
	Known    map[string]string `json:"known"`
	Left     string            `json:"left"`
	Right    string            `json:"right"`
	Both     bool              `json:"both"`
	Layer    string            `json:"layer"`
	Except   string            `json:"except"`
	People   []string          `json:"people"`
	Order    int               `json:"order"`
	X        int               `json:"x"`
	Y        int               `json:"y"`
	Minutes  int               `json:"minutes"`
	Due      string            `json:"due"`
	Phase    string            `json:"phase"`
	Revision string            `json:"revision"`
	Block    string            `json:"block"`
	Stale    bool              `json:"stale"`

	LinkVersion string            `json:"linkVersion,omitempty"` // 作者打开关联时的原始版本及人物映射，保存前清除。
	LinkTargets map[string]string `json:"linkTargets,omitempty"`
	MergeStart  string            `json:"mergeStart,omitempty"`
}

type StoryReader interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func StoryOrder(db StoryReader) (map[string]int, error) {
	rows, err := db.Query("SELECT id FROM sections ORDER BY sort_key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	order := map[string]int{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		order[id] = len(order) + 1
	}
	return order, rows.Err()
}

// 旧作品的后章事实可能没有标记过期，读取和重新绑定时均核对原定稿。
const obsoleteFinal = `r.source='定稿' AND NOT EXISTS(
	SELECT 1 FROM story_finals f WHERE f.chapter=r.chapter_id AND f.revision=r.id AND f.stale=0)`

var ErrObserverUnavailable = errors.New("本章没有该人物的有效档案，请重新选择观察者")

func StorySnapshot(db StoryReader, chapter, observer string) ([]StoryEntry, error) {
	order, err := StoryOrder(db)
	if err != nil {
		return nil, err
	}
	pos := order[chapter]
	if pos == 0 || observer == "" {
		return nil, errors.New("请选择章节与观察者")
	}
	rows, err := db.Query(`SELECT e.body,e.stale OR EXISTS(
	SELECT 1 FROM revisions r WHERE r.id=e.revision AND e.body->>'kind'='事实' AND `+obsoleteFinal+`)
 FROM story_entries e JOIN sections s ON s.id=e.chapter
 WHERE s.sort_key<=(SELECT sort_key FROM sections WHERE id=?) ORDER BY s.sort_key,e.rowid`, chapter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	latest := map[string]StoryEntry{}
	ids := []string{}
	for rows.Next() {
		var raw string
		var stale bool
		var e StoryEntry
		if err = rows.Scan(&raw, &stale); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &e); err != nil {
			return nil, err
		}
		if _, ok := latest[e.ID]; !ok {
			ids = append(ids, e.ID)
		}
		e.Stale = stale
		latest[e.ID] = e
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// 旧作品只在本次人物快照中排除无效知情，保留原记录供作者校正。
	if observer != "作者" && observer != "读者" {
		gaps, err := KnowledgeGaps(db, observer)
		if err != nil {
			return nil, err
		}
		for _, gap := range gaps {
			if e := latest[gap.Entry]; e.From == gap.From && e.Known[observer] == gap.When {
				delete(e.Known, observer)
			}
		}
	}
	// 两份档案均可见时才展示合并别名并重定向关联。
	visible := map[string]bool{}
	for id, e := range latest {
		if e.To != "" && pos > order[e.To] {
			continue
		}
		if observer != "作者" {
			if e.Stale || e.Status != "已确认" {
				continue
			}
			start := e.Known[observer]
			if observer == "读者" {
				start = e.Read
			}
			if id != observer && (order[start] == 0 || order[start] > pos) {
				continue
			}
		}
		visible[id] = true
	}
	if observer != "作者" && observer != "读者" && (!visible[observer] || latest[observer].Kind != "人物") {
		return nil, ErrObserverUnavailable
	}
	merged, err := db.Query("SELECT src,dst,chapter,body FROM story_merges")
	if err != nil {
		return nil, err
	}
	defer merged.Close()
	redirects := map[string]string{}
	for merged.Next() {
		var src, dst, from, raw string
		if err = merged.Scan(&src, &dst, &from, &raw); err != nil {
			return nil, err
		}
		if order[from] > pos || !visible[dst] || !visible[src] {
			continue
		}
		redirects[src] = dst
		delete(visible, src)
		var profile MergeProfile
		if err = json.Unmarshal([]byte(raw), &profile); err != nil {
			return nil, err
		}
		target := latest[dst]
		fields, ok := profile.Versions[target.From]
		if order[target.From] <= order[from] {
			target.From, fields, ok = from, profile.MergeFields, true
		}
		if ok {
			target.Alias, target.Detail = fields.Alias, fields.Detail
			if observer == "作者" {
				target.MergeStart = from
			}
			latest[dst] = target
		}
	}
	if err = merged.Err(); err != nil {
		return nil, err
	}
	out := []StoryEntry{}
	for _, id := range ids {
		if !visible[id] {
			continue
		}
		e := latest[id]
		resolve := func(id string) string {
			dst := redirects[id]
			if dst == "" {
				return id
			}
			if observer == "作者" {
				if e.LinkTargets == nil {
					e.LinkVersion = e.From
					e.LinkTargets = map[string]string{}
				}
				e.LinkTargets[id] = dst
			}
			return dst
		}
		e.Left, e.Right = resolve(e.Left), resolve(e.Right)
		if e.Left != "" && (!visible[e.Left] || !visible[e.Right]) {
			continue
		}
		people := []string{}
		for _, who := range e.People {
			person := resolve(who)
			// 作者回看历史事件时保留已退场者，避免修改说明时丢失原参与人。
			if (observer == "作者" || visible[person]) && !slices.Contains(people, person) {
				people = append(people, person)
			}
		}
		e.People = people
		if observer != "作者" {
			e.Known = nil
			e.Read, e.Due, e.To = "", "", ""
			e.Revision, e.Block = "", ""
		}
		out = append(out, e)
	}
	return out, nil
}

func (a *State) StoryList(p, c, who string, kinds ...string) ([]StoryEntry, error) {
	db, err := a.Project(p)
	if err != nil {
		return nil, err
	}
	entries, err := StorySnapshot(db, c, who)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(entries, func(e StoryEntry) bool { return len(kinds) > 0 && !slices.Contains(kinds, e.Kind) }), nil
}

func StoryFind(entries []StoryEntry, id string) (StoryEntry, error) {
	for _, e := range entries {
		if e.ID == id {
			return e, nil
		}
	}
	return StoryEntry{}, errors.New("当前视角无可用记录")
}
