package shared

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/world"
)

// 在恢复事务内检查全部版本，包括已被覆盖或尚未披露的记录。
func checkArchiveRecords(tx *sql.Tx) error {
	order, err := store.StoryOrder(tx)
	if err != nil {
		return err
	}
	kinds := map[string]string{}
	err = walkArchiveRows(tx, "SELECT DISTINCT id,json_extract(body,'$.kind') FROM story_entries", func(row []any) error {
		id, _ := row[0].(string)
		kind, _ := row[1].(string)
		if id == "" || !slices.Contains([]string{"国家", "宗门", "地点", "规则", "技能", "境界", "人物", "事件", "关系", "路线", "地图", "事实", "伏笔"}, kind) || kinds[id] != "" {
			return errors.New("设定编号或类型异常")
		}
		kinds[id] = kind
		return nil
	})
	if err != nil {
		return fmt.Errorf("备份中的人物或设定无法读取：%w", err)
	}
	err = walkArchiveRows(tx, `SELECT id,chapter,body,coalesce(revision,'') FROM story_entries`, func(row []any) error {
		var e store.StoryEntry
		chapter, _ := row[1].(string)
		raw, _ := row[2].(string)
		if json.Unmarshal([]byte(raw), &e) != nil || e.ID != row[0] || e.From != row[1] || e.Revision != row[3] || strings.TrimSpace(e.Name) == "" ||
			!slices.Contains([]string{"已确认", "草案", "废止", "归档"}, e.Status) || (e.Revision == "") != (e.Block == "") {
			return fmt.Errorf("第 %d 章设定或证据格式异常", order[chapter])
		}
		if e.Kind == "地图" && !world.ValidMap(e.Detail) {
			return fmt.Errorf("第 %d 章底图格式异常", order[chapter])
		}
		for _, c := range []string{e.To, e.Read, e.Due} {
			if c != "" && order[c] == 0 {
				return errors.New("设定引用了不存在的章节")
			}
		}
		for who, c := range e.Known {
			if kinds[who] != "人物" || order[c] == 0 {
				return errors.New("知情人或得知章节不存在")
			}
		}
		for _, who := range e.People {
			if kinds[who] != "人物" {
				return errors.New("事件或伏笔参与者不存在")
			}
		}
		if e.Kind == "关系" || e.Kind == "路线" {
			l, r := kinds[e.Left], kinds[e.Right]
			if l == "" || r == "" || e.Left == e.Right || l == "关系" || r == "关系" || l == "路线" || r == "路线" || e.Kind == "路线" && (l != "地点" || r != "地点") {
				return fmt.Errorf("第 %d 章关系或路线端点异常", order[e.From])
			}
		} else if e.Left != "" || e.Right != "" {
			return errors.New("设定包含非法关系端点")
		}
		return nil
	})
	if err != nil {
		return err
	}
	merged := map[string]bool{}
	err = walkArchiveRows(tx, "SELECT src,dst,body FROM story_merges", func(row []any) error {
		src, _ := row[0].(string)
		dst, _ := row[1].(string)
		raw, _ := row[2].(string)
		var m store.MergeProfile
		if json.Unmarshal([]byte(raw), &m) != nil || kinds[src] != "人物" || kinds[dst] != "人物" || src == dst || merged[src] || merged[dst] {
			return errors.New("人物合并记录异常")
		}
		merged[src], merged[dst] = true, true
		return nil
	})
	if err != nil {
		return err
	}
	if err = store.CheckStoryChanges(tx, nil); err != nil {
		return err
	}
	var issue string
	err = tx.QueryRow(`SELECT CASE
	WHEN EXISTS(SELECT 1 FROM pragma_foreign_key_check) THEN '记录引用'
	WHEN EXISTS(SELECT 1 FROM story_entries WHERE stale NOT IN (0,1)) THEN '设定状态'
	WHEN EXISTS(SELECT 1 FROM story_entries e JOIN revisions r ON e.revision=r.id
		WHERE NOT EXISTS(SELECT 1 FROM json_each(r.blocks_json) b WHERE b.value->>'id'=e.body->>'block')) THEN '原文证据段落'
	WHEN EXISTS(SELECT 1 FROM story_merges WHERE json_type(body,'$.alias') IS NOT 'text' OR json_type(body,'$.detail') IS NOT 'text') THEN '合并字段'
	WHEN EXISTS(SELECT 1 FROM story_finals f JOIN revisions r ON r.id=f.revision JOIN drafts d ON d.chapter_id=f.chapter
		WHERE f.stale NOT IN (0,1) OR r.chapter_id<>f.chapter OR r.source<>'定稿' OR (f.stale=0 AND r.blocks_json<>d.blocks_json)) THEN '定稿与正文'
	WHEN EXISTS(SELECT 1 FROM summaries m JOIN revisions r ON r.id=m.revision LEFT JOIN story_finals f ON f.chapter=m.chapter
		WHERE m.locked NOT IN (0,1) OR m.stale NOT IN (0,1) OR r.chapter_id<>m.chapter OR f.revision IS NULL OR (m.stale=0 AND (m.revision<>f.revision OR f.stale<>0))
		OR (m.observer NOT IN ('作者','读者') AND NOT EXISTS(SELECT 1 FROM story_entries e WHERE e.id=m.observer AND e.body->>'kind'='人物'))) THEN '摘要来源或视角'
	WHEN EXISTS(SELECT 1 FROM story_jobs j JOIN revisions r ON r.id=j.revision WHERE r.source<>'定稿' OR j.state NOT IN ('待重建','待核对','过期','已完成')) THEN '记忆任务'
	WHEN EXISTS(SELECT 1 FROM catalog_entries WHERE coalesce(trim(title),'')='') THEN '书目标题'
	WHEN EXISTS(SELECT 1 FROM sources s LEFT JOIN grants g ON g.source_id=s.id WHERE g.source_id IS NULL OR s.entry_id IS NULL) THEN '素材来源与授权'
	WHEN EXISTS(SELECT 1 FROM notes n WHERE NOT EXISTS(SELECT 1 FROM note_sources WHERE note_id=n.id)) THEN '素材卡来源'
	WHEN EXISTS(SELECT 1 FROM ai_runs a LEFT JOIN sections s ON s.id=a.chapter WHERE s.id IS NULL) THEN '对话所属章节'
	ELSE '' END`).Scan(&issue)
	if err != nil {
		return err
	}
	if issue != "" {
		return fmt.Errorf("备份中的%s异常，请核对原作品", issue)
	}
	return walkArchiveRows(tx, "SELECT chapters,body FROM sources", func(row []any) error {
		var titles []string
		var body [][]string
		headers, _ := row[0].(string)
		content, _ := row[1].(string)
		if json.Unmarshal([]byte(headers), &titles) != nil || json.Unmarshal([]byte(content), &body) != nil || len(titles) == 0 || len(titles) != len(body) {
			return errors.New("素材目录与章节内容不符")
		}
		return nil
	})
}
