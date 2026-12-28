package main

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
type GraphFilter struct {
	Center string   `json:"center"`
	Depth  int      `json:"depth"`
	Layers []string `json:"layers"`
}
type StoryGraph struct {
	Nodes []StoryEntry `json:"nodes"`
	Edges []StoryEntry `json:"edges"`
}
type storyReader interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func storyOrder(db storyReader) (map[string]int, error) {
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

type mergeFields struct {
	Alias  string `json:"alias"`
	Detail string `json:"detail"`
}

type mergeProfile struct {
	mergeFields
	Versions map[string]mergeFields `json:"versions,omitempty"`
}

// 旧作品的后章事实可能没有标记过期，读取和重新绑定时均核对原定稿。
const obsoleteFinal = `r.source='定稿' AND NOT EXISTS(
	SELECT 1 FROM story_finals f WHERE f.chapter=r.chapter_id AND f.revision=r.id AND f.stale=0)`

func storySnapshot(db storyReader, chapter, observer string) ([]StoryEntry, error) {
	order, err := storyOrder(db)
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
	if observer != "作者" && observer != "读者" && latest[observer].Kind != "人物" {
		return nil, errors.New("观察者在本章尚未登场")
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
		var profile mergeProfile
		if err = json.Unmarshal([]byte(raw), &profile); err != nil {
			return nil, err
		}
		target := latest[dst]
		fields, ok := profile.Versions[target.From]
		if order[target.From] <= order[from] {
			target.From, fields, ok = from, profile.mergeFields, true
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
func (a *App) storyList(p, c, who string, kinds ...string) ([]StoryEntry, error) {
	db, err := a.project(p)
	if err != nil {
		return nil, err
	}
	entries, err := storySnapshot(db, c, who)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(entries, func(e StoryEntry) bool { return len(kinds) > 0 && !slices.Contains(kinds, e.Kind) }), nil
}
func (a *App) ListWorldEntries(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "国家", "宗门", "地点", "规则", "技能", "境界")
}
func (a *App) ListCharacters(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "人物")
}
func (a *App) ListEvents(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "事件")
}
func (a *App) ListClues(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "伏笔")
}
func (a *App) GetMap(p, c, who string) ([]StoryEntry, error) {
	return a.storyList(p, c, who, "地点", "路线", "地图")
}

func (a *App) QueryGraph(p, c, who string, f GraphFilter) (StoryGraph, error) {
	g := StoryGraph{Nodes: []StoryEntry{}, Edges: []StoryEntry{}}
	entries, err := a.storyList(p, c, who)
	if err != nil {
		return g, err
	}
	for _, e := range entries {
		if e.Kind == "地图" {
			continue
		}
		if e.Kind == "关系" || e.Kind == "路线" {
			if len(f.Layers) == 0 || slices.Contains(f.Layers, e.Layer) {
				g.Edges = append(g.Edges, e)
			}
		} else {
			g.Nodes = append(g.Nodes, e)
		}
	}
	if f.Center != "" {
		focus := map[string]int{f.Center: 0}
		for level := 0; level < min(2, max(1, f.Depth)); level++ {
			for _, e := range g.Edges {
				for _, v := range [][2]string{{e.Left, e.Right}, {e.Right, e.Left}} {
					d, ok := focus[v[0]]
					_, seen := focus[v[1]]
					if ok && d == level && !seen {
						focus[v[1]] = level + 1
					}
				}
			}
		}
		g.Nodes = slices.DeleteFunc(g.Nodes, func(e StoryEntry) bool { _, ok := focus[e.ID]; return !ok })
		g.Edges = slices.DeleteFunc(g.Edges, func(e StoryEntry) bool { _, l := focus[e.Left]; _, r := focus[e.Right]; return !l || !r })
	}
	return g, nil
}
func storyFind(entries []StoryEntry, id string) (StoryEntry, error) {
	for _, e := range entries {
		if e.ID == id {
			return e, nil
		}
	}
	return StoryEntry{}, errors.New("当前视角无可用记录")
}
func (a *App) GetCharacter(p, c, who, id string) (StoryEntry, error) {
	list, err := a.ListCharacters(p, c, who)
	if err != nil {
		return StoryEntry{}, err
	}
	return storyFind(list, id)
}
func (a *App) GetRelation(p, c, who, id string) (StoryEntry, error) {
	list, err := a.storyList(p, c, who, "关系", "路线")
	if err != nil {
		return StoryEntry{}, err
	}
	return storyFind(list, id)
}
func (a *App) CharacterTimeline(p, c, who, id string) ([]StoryEntry, error) {
	list, err := a.storyList(p, c, who)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(e StoryEntry) bool {
		return e.ID != id && e.Left != id && e.Right != id && !slices.Contains(e.People, id)
	}), nil
}
