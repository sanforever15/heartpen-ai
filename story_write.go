package main

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"
)

func (a *App) SaveWorldEntry(p string, e StoryEntry) (StoryEntry, error) {
	if !slices.Contains([]string{"国家", "宗门", "地点", "规则", "技能", "境界"}, e.Kind) {
		return e, errors.New("请选择设定类型")
	}
	return a.saveStory(p, e, e.Kind)
}
func (a *App) SaveCharacter(p string, e StoryEntry) (StoryEntry, error) {
	return a.saveStory(p, e, "人物")
}
func (a *App) SaveEvent(p string, e StoryEntry) (StoryEntry, error) {
	return a.saveStory(p, e, "事件")
}
func (a *App) SaveClue(p string, e StoryEntry) (StoryEntry, error) {
	if e.Phase == "" {
		e.Phase = "埋设"
	}
	if !slices.Contains([]string{"埋设", "推进", "回收", "放弃"}, e.Phase) {
		return e, errors.New("请选择有效的伏笔进度")
	}
	return a.saveStory(p, e, "伏笔")
}
func (a *App) SaveFact(p string, e StoryEntry) (StoryEntry, error) {
	if e.ID == "" || e.Block == "" {
		return e, errors.New("请在定稿时确认事实，并保留原文证据")
	}
	return a.saveStory(p, e, "事实")
}
func (a *App) SaveRoute(p string, e StoryEntry) (StoryEntry, error) {
	e.Layer = "背景"
	return a.saveStory(p, e, "路线")
}
func (a *App) SaveRelation(p string, e StoryEntry) (StoryEntry, error) {
	return a.saveStory(p, e, "关系")
}
func validMap(data string) bool {
	header, body, ok := strings.Cut(data, ",")
	if !ok || len(data) > 8<<20 || (header != "data:image/png;base64" && header != "data:image/jpeg;base64") {
		return false
	}
	_, format, err := image.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(body)))
	return err == nil && header == "data:image/"+format+";base64"
}
func (a *App) SaveMap(p string, e StoryEntry) (StoryEntry, error) {
	if !validMap(e.Detail) {
		return e, errors.New("请选择授权 PNG 或 JPEG 底图")
	}
	return a.saveStory(p, e, "地图")
}
func (a *App) ArchiveCharacter(p, c, id string) (StoryEntry, error) {
	e, err := a.GetCharacter(p, c, "作者", id)
	if err != nil {
		return e, err
	}
	e.From, e.Status = c, "归档"
	return a.SaveCharacter(p, e)
}

func (a *App) saveStory(p string, e StoryEntry, kind string) (StoryEntry, error) {
	db, err := a.project(p)
	if err != nil {
		return e, err
	}
	tx, err := beginEdit(db)
	if err != nil {
		return e, err
	}
	defer tx.Rollback()
	e.Kind = kind
	if err = writeStory(tx, &e); err != nil {
		return e, err
	}
	if err = invalidateSummaries(tx, e.From); err != nil {
		return e, err
	}
	return e, tx.Commit()
}
func writeStory(tx *sql.Tx, e *StoryEntry) error {
	e.Name = strings.TrimSpace(e.Name)
	if e.Name == "" || len(e.Name) > 4096 || len(e.Detail) > 8<<20 || e.X < 0 || e.X > 100 || e.Y < 0 || e.Y > 100 || e.Minutes < 0 || e.Minutes > 10000000 {
		return errors.New("请检查名称、说明长度、坐标与耗时")
	}
	if e.Status == "" {
		e.Status = "已确认"
	}
	if !slices.Contains([]string{"已确认", "草案", "废止", "归档"}, e.Status) {
		return errors.New("无效状态")
	}
	order, err := storyOrder(tx)
	if err != nil {
		return err
	}
	if order[e.From] == 0 || e.To != "" && order[e.To] < order[e.From] || e.Read != "" && order[e.Read] == 0 || e.Due != "" && order[e.Due] == 0 {
		return errors.New("章节范围无效")
	}
	updating := e.ID != ""
	validate := updating || e.Kind == "关系" || e.Kind == "路线" || e.Kind == "伏笔"
	var prior map[string]error
	if !updating {
		e.ID = newID()
	} else {
		var kind string
		if err = tx.QueryRow("SELECT json_extract(body,'$.kind') FROM story_entries WHERE id=? LIMIT 1", e.ID).Scan(&kind); err != nil || kind != e.Kind {
			return errors.New("原记录不存在或类型不一致")
		}
	}
	if validate {
		if prior, err = storyIssues(tx); err != nil {
			return err
		}
	}
	all, err := storySnapshot(tx, e.From, "作者")
	if err != nil {
		return err
	}
	kinds := map[string]string{}
	var mergeStart string
	for _, v := range all {
		kinds[v.ID] = v.Kind
		if v.ID == e.ID {
			mergeStart = v.MergeStart
		}
	}
	record := *e
	record.MergeStart = ""
	record.LinkTargets = nil
	if record.LinkVersion != "" {
		if err := originalLinks(tx, &record, kinds, e.LinkTargets); err != nil {
			return err
		}
	}
	for _, id := range record.People {
		if kinds[id] != "人物" {
			return errors.New("参与者尚未登场")
		}
	}
	for who, when := range e.Known {
		var count int
		if err = tx.QueryRow("SELECT count(*) FROM story_entries WHERE id=? AND json_extract(body,'$.kind')='人物'", who).Scan(&count); err != nil {
			return err
		}
		if count == 0 || order[when] == 0 {
			return errors.New("请检查知情人与得知章节")
		}
	}
	if e.Kind == "关系" || e.Kind == "路线" {
		left, right := kinds[record.Left], kinds[record.Right]
		if left == "" || right == "" || record.Left == record.Right || e.Left == e.Right || left == "关系" || right == "关系" || left == "路线" || right == "路线" {
			return errors.New("请选择两个不同且已生效的端点")
		}
		if e.Kind == "路线" && (left != "地点" || right != "地点") {
			return errors.New("路线需连接两个地点")
		}
		if e.Name == "习得" && (left != "人物" || right != "技能" && right != "境界") {
			return errors.New("请选择人物与技能或境界")
		}
		if e.Name == "归属" || e.Name == "隶属" {
			if e.Both || right != "国家" && right != "宗门" {
				return errors.New("归属须单向指向国家或宗门")
			}
		}
	} else if e.Left != "" || e.Right != "" {
		return errors.New("仅关系与路线可设置端点")
	}
	if e.Block != "" || e.Revision != "" {
		if e.Revision == "" {
			e.Revision = newID()
			if _, err = tx.Exec(`INSERT INTO revisions SELECT ?,chapter_id,version,'原文证据',blocks_json,? FROM drafts WHERE chapter_id=?`, e.Revision, nowText(), e.From); err != nil {
				return err
			}
		}
		var raw, section string
		if updating && e.Kind == "事实" {
			var obsolete bool
			if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM revisions r WHERE r.id=? AND `+obsoleteFinal+`)`, e.Revision).Scan(&obsolete); err != nil {
				return err
			}
			if obsolete {
				return errors.New("原定稿已失效，请重新绑定事实证据")
			}
		}
		if err = tx.QueryRow("SELECT r.blocks_json,r.chapter_id FROM revisions r JOIN drafts d ON r.chapter_id=d.chapter_id AND r.blocks_json=d.blocks_json WHERE r.id=?", e.Revision).Scan(&raw, &section); err != nil {
			return errors.New("原文已变更，请重新绑定证据")
		}
		blocks, err := decodeBlocks(raw, nil)
		if order[section] > order[e.From] || err != nil || !slices.ContainsFunc(blocks, func(b Block) bool { return b.ID == e.Block && strings.TrimSpace(b.Text) != "" }) {
			return errors.New("证据须指向生效时已经存在的非空段落")
		}
	}
	e.Stale = false
	record.Stale, record.Revision = false, e.Revision
	if e.Kind == "人物" {
		// 各章的合并字段只存入合并记录，撤销时保留独立档案中的其他修改。
		if e.MergeStart != "" && e.MergeStart != mergeStart {
			return errors.New("本章未应用这份合并档案，请重新打开人物档案")
		}
		if mergeStart != "" {
			var body string
			if err = tx.QueryRow("SELECT body FROM story_merges WHERE dst=?", e.ID).Scan(&body); err != nil {
				return err
			}
			var profile mergeProfile
			if err = json.Unmarshal([]byte(body), &profile); err != nil {
				return err
			}
			fields := mergeFields{e.Alias, e.Detail}
			if e.From == mergeStart {
				profile.mergeFields = fields
			} else {
				if profile.Versions == nil {
					profile.Versions = make(map[string]mergeFields)
				}
				profile.Versions[e.From] = fields
			}
			data, err := json.Marshal(profile)
			if err != nil {
				return err
			}
			if _, err = tx.Exec("UPDATE story_merges SET body=? WHERE dst=?", string(data), e.ID); err != nil {
				return err
			}
			err = tx.QueryRow(`SELECT json_extract(body,'$.alias'),json_extract(body,'$.detail') FROM story_entries e JOIN sections s ON s.id=e.chapter
 WHERE e.id=? AND s.sort_key<=(SELECT sort_key FROM sections WHERE id=?) ORDER BY s.sort_key DESC LIMIT 1`, e.ID, e.From).Scan(&record.Alias, &record.Detail)
			if err != nil {
				return err
			}
		}
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	// 习得是单次事件，作者改正日期时，旧日期不应继续授予能力。
	if e.Kind == "关系" && e.Name == "习得" {
		var previous string
		err = tx.QueryRow("SELECT chapter FROM story_entries WHERE id=? AND json_extract(body,'$.name')='习得'", e.ID).Scan(&previous)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if previous != "" && order[previous] < order[e.From] {
			if err = invalidateSummaries(tx, previous); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("UPDATE story_entries SET chapter=? WHERE id=? AND json_extract(body,'$.name')='习得'", e.From, e.ID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`INSERT INTO story_entries(id,chapter,body,revision) VALUES(?,?,?,NULLIF(?,''))
 ON CONFLICT(id,chapter) DO UPDATE SET body=excluded.body,revision=excluded.revision,stale=0`, e.ID, e.From, string(raw), e.Revision); err != nil {
		return err
	}
	// 修改已有档案会影响后章引用。合并编辑要按还原后的原始编号校验。
	if validate {
		return checkStoryChanges(tx, prior)
	}
	return nil
}

// 只还原因合并而显示为另一人的关联，保留作者手动更换的端点和增删的参与者。
func originalLinks(tx *sql.Tx, record *StoryEntry, kinds, targets map[string]string) error {
	var raw string
	var old StoryEntry
	if err := tx.QueryRow("SELECT body FROM story_entries WHERE id=? AND chapter=?", record.ID, record.LinkVersion).Scan(&raw); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(raw), &old); err != nil {
		return err
	}
	record.LinkVersion = ""
	record.People = slices.Clone(record.People)
	rows, err := tx.Query(`SELECT m.src,m.dst,s.sort_key<=c.sort_key FROM story_merges m
		JOIN sections s ON s.id=m.chapter JOIN sections c ON c.id=?`, record.From)
	if err != nil {
		return err
	}
	defer rows.Close()
	matched := 0
	for rows.Next() {
		var src, dst string
		var active bool
		if err = rows.Scan(&src, &dst, &active); err != nil {
			return err
		}
		if targets[src] != dst {
			continue
		}
		matched++
		if active && kinds[dst] == "人物" {
			kinds[src] = "人物"
		}
		if old.Left == src && record.Left == dst {
			record.Left = src
		}
		if old.Right == src && record.Right == dst {
			record.Right = src
		}
		if i := slices.Index(record.People, dst); i >= 0 && slices.Contains(old.People, src) {
			if slices.Contains(old.People, dst) {
				record.People = append(record.People, src)
			} else {
				record.People[i] = src
			}
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if matched == 0 || matched != len(targets) {
		return errors.New("人物合并已变更，请重新打开记录后再编辑")
	}
	return nil
}

func invalidateSummaries(tx *sql.Tx, chapter string) error {
	_, err := tx.Exec(`UPDATE summaries SET stale=1 WHERE stale=0 AND chapter IN
 (SELECT id FROM sections WHERE sort_key>=(SELECT sort_key FROM sections WHERE id=?))`, chapter)
	return err
}
func collectEdgeIssues(tx *sql.Tx, issues map[string]error) error {
	// 关系、端点和合并开始生效，或合并一方退场，都可能改变已有关系的指向。
	rows, err := tx.Query(`WITH edges AS (
		SELECT chapter,body->>'left' AS l,body->>'right' AS r FROM story_entries WHERE body->>'kind' IN ('关系','路线')
	), people AS (SELECT src AS id FROM story_merges UNION SELECT dst FROM story_merges),
	points AS (
		SELECT chapter FROM edges UNION SELECT chapter FROM story_merges
		UNION SELECT chapter FROM story_entries WHERE id IN (SELECT l FROM edges UNION SELECT r FROM edges UNION SELECT id FROM people)
		UNION SELECT n.id FROM story_entries e JOIN sections s ON s.id=e.body->>'to'
			JOIN sections n ON n.sort_key=s.sort_key+1 WHERE e.id IN people
	)
	SELECT s.id,s.sort_key FROM sections s JOIN points p ON p.chapter=s.id WHERE EXISTS(SELECT 1 FROM edges)`)
	if err != nil {
		return err
	}
	chapters := map[string]int{}
	for rows.Next() {
		var c string
		var pos int
		if err = rows.Scan(&c, &pos); err != nil {
			rows.Close()
			return err
		}
		chapters[c] = pos
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for c, pos := range chapters {
		all, err := storySnapshot(tx, c, "作者")
		if err != nil {
			return err
		}
		parents := map[string]string{}
		seen := map[[3]string]string{}
		for _, e := range all {
			if e.Left == "" || e.Status != "已确认" || e.Stale {
				continue
			}
			report := func(reason, other string) {
				key := fmt.Sprintf("%q", []string{reason, c, e.ID, e.Left, e.Right, other})
				issues[key] = fmt.Errorf("第 %d 章%s", pos, reason)
			}
			other := seen[[3]string{e.Left, e.Name, e.Right}]
			if e.Both && other == "" {
				other = seen[[3]string{e.Right, e.Name, e.Left}]
			}
			if other != "" || e.Left == e.Right {
				report("存在重复关系或自身指向", other)
				continue
			}
			seen[[3]string{e.Left, e.Name, e.Right}] = e.ID
			if e.Both {
				seen[[3]string{e.Right, e.Name, e.Left}] = e.ID
			}
			if e.Name == "归属" || e.Name == "隶属" {
				if parents[e.Left] != "" {
					report("已有归属，请编辑原关系或设置结束章节", parents[e.Left])
					continue
				}
				parents[e.Left] = e.Right
				for p := e.Right; p != ""; p = parents[p] {
					if p == e.Left {
						report("禁止循环隶属", p)
						delete(parents, e.Left)
						break
					}
				}
			}
		}
	}
	return nil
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

// 旧作品可逐条修正。按记录、版本和引用对象比较，不能用修好一处来抵消新错误。
func checkStoryChanges(tx *sql.Tx, prior map[string]error) error {
	issues, err := storyIssues(tx)
	if err != nil {
		return err
	}
	for key, issue := range issues {
		if prior[key] == nil {
			return issue
		}
	}
	return nil
}

// 与 storySnapshot 一致，先找当时最新的档案，再判断结束章。
func storyIssues(tx *sql.Tx) (map[string]error, error) {
	rows, err := tx.Query(`WITH points AS (
		SELECT src,dst,chapter,NULL AS version FROM story_merges
		UNION ALL SELECT m.src,m.dst,m.chapter,v.key FROM story_merges m,json_each(m.body,'$.versions') v
	), refs(id,chapter,target,person) AS (
		SELECT e.id,e.chapter,p.value,1 FROM story_entries e,json_each(e.body,'$.people') p WHERE p.value IS NOT NULL
		UNION ALL SELECT id,chapter,body->>'left',0 FROM story_entries WHERE body->>'kind' IN ('关系','路线')
		UNION ALL SELECT id,chapter,body->>'right',0 FROM story_entries WHERE body->>'kind' IN ('关系','路线')
		UNION ALL SELECT dst,coalesce(version,chapter),src,1 FROM points
		UNION ALL SELECT dst,coalesce(version,chapter),dst,1 FROM points
	), clues AS (
		SELECT e.id,e.chapter,s.sort_key AS pos,e.body->>'name' AS name,e.body->>'due' AS due,
			coalesce(nullif(e.body->>'phase',''),'埋设') AS phase,
			min(s.sort_key) OVER (PARTITION BY e.id) AS first,
			lag(e.body->>'phase') OVER (PARTITION BY e.id ORDER BY s.sort_key) AS previous
		FROM story_entries e JOIN sections s ON s.id=e.chapter WHERE e.body->>'kind'='伏笔'
	)
	SELECT json_array('伏笔进度',id,chapter,phase),pos,'伏笔《'||name||'》须先埋设，后续可推进、回收或放弃，结束后不能再追加进度'
	FROM clues WHERE (pos=first AND phase<>'埋设')
		OR (pos>first AND (phase NOT IN ('推进','回收','放弃') OR previous IN ('回收','放弃')))
	UNION ALL
	SELECT json_array('伏笔期限',c.id,c.chapter,c.due),c.pos,'伏笔《'||c.name||'》的预期回收章不能早于首次埋设章'
	FROM clues c JOIN sections d ON d.id=c.due WHERE d.sort_key<c.first
	UNION ALL
	SELECT json_array('合并',p.dst,p.version),coalesce(s.sort_key,start.sort_key),'人物合并版本顺序异常'
	FROM points p JOIN sections start ON start.id=p.chapter LEFT JOIN sections s ON s.id=p.version
	WHERE p.version IS NOT NULL AND (s.id IS NULL OR s.sort_key<=start.sort_key OR NOT EXISTS(
		SELECT 1 FROM story_entries WHERE id=p.dst AND chapter=p.version))
	UNION ALL
	SELECT json_array('区间',e.id,e.chapter),s.sort_key,'《'||(e.body->>'name')||'》结束章早于生效章'
	FROM story_entries e JOIN sections s ON s.id=e.chapter JOIN sections last ON last.id=e.body->>'to'
	WHERE last.sort_key<s.sort_key
	UNION ALL
	SELECT json_array('引用',r.id,r.chapter,r.target),s.sort_key,
	CASE WHEN r.person=1 AND (e.id IS NULL OR e.body->>'kind'='人物') THEN '人物合并时间异常，请核对双方档案'
	ELSE '《'||(e.body->>'name')||'》引用的档案不在有效期内' END
	FROM refs r JOIN sections s ON s.id=r.chapter LEFT JOIN story_entries e ON e.id=r.id AND e.chapter=r.chapter
	WHERE NOT EXISTS (
		SELECT 1 FROM story_entries h LEFT JOIN sections finish ON finish.id=h.body->>'to'
		WHERE h.id=r.target AND (r.person=0 OR h.body->>'kind'='人物') AND h.chapter=(
			SELECT v.chapter FROM story_entries v JOIN sections c ON c.id=v.chapter
			WHERE v.id=r.target AND c.sort_key<=s.sort_key ORDER BY c.sort_key DESC LIMIT 1)
		AND (coalesce(h.body->>'to','')='' OR finish.sort_key>=s.sort_key))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	issues := map[string]error{}
	for rows.Next() {
		var key, reason string
		var pos int
		if err = rows.Scan(&key, &pos, &reason); err != nil {
			return nil, err
		}
		issues[key] = fmt.Errorf("第 %d 章%s", pos, reason)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return issues, collectEdgeIssues(tx, issues)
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
