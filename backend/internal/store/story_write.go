package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

func InvalidateSummaries(tx *sql.Tx, chapter string) error {
	_, err := tx.Exec(`UPDATE summaries SET stale=1 WHERE stale=0 AND chapter IN
 (SELECT id FROM sections WHERE sort_key>=(SELECT sort_key FROM sections WHERE id=?))`, chapter)
	return err
}

type MergeFields struct {
	Alias  string `json:"alias"`
	Detail string `json:"detail"`
}

type MergeProfile struct {
	MergeFields
	Versions map[string]MergeFields `json:"versions,omitempty"`
}

func (a *State) SaveStory(p string, e StoryEntry, kind string) (StoryEntry, error) {
	db, err := a.Project(p)
	if err != nil {
		return e, err
	}
	tx, err := BeginEdit(db)
	if err != nil {
		return e, err
	}
	defer tx.Rollback()
	e.Kind = kind
	if err = WriteStory(tx, &e); err != nil {
		return e, err
	}
	if err = InvalidateSummaries(tx, e.From); err != nil {
		return e, err
	}
	return e, tx.Commit()
}

func WriteStory(tx *sql.Tx, e *StoryEntry) error {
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
	order, err := StoryOrder(tx)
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
		e.ID = NewID()
	} else {
		var kind string
		if err = tx.QueryRow("SELECT json_extract(body,'$.kind') FROM story_entries WHERE id=? LIMIT 1", e.ID).Scan(&kind); err != nil || kind != e.Kind {
			return errors.New("原记录不存在或类型不一致")
		}
	}
	if validate {
		if prior, err = StoryIssues(tx); err != nil {
			return err
		}
	}
	all, err := StorySnapshot(tx, e.From, "作者")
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
			e.Revision = NewID()
			if _, err = tx.Exec(`INSERT INTO revisions SELECT ?,chapter_id,version,'原文证据',blocks_json,? FROM drafts WHERE chapter_id=?`, e.Revision, NowText(), e.From); err != nil {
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
		blocks, err := DecodeBlocks(raw, nil)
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
			var profile MergeProfile
			if err = json.Unmarshal([]byte(body), &profile); err != nil {
				return err
			}
			fields := MergeFields{e.Alias, e.Detail}
			if e.From == mergeStart {
				profile.MergeFields = fields
			} else {
				if profile.Versions == nil {
					profile.Versions = make(map[string]MergeFields)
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
			if err = InvalidateSummaries(tx, previous); err != nil {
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
		return CheckStoryChanges(tx, prior)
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
