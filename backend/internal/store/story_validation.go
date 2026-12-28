package store

import (
	"database/sql"
	"fmt"
)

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
		all, err := StorySnapshot(tx, c, "作者")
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

// 旧作品可逐条修正。按记录、版本和引用对象比较，不能用修好一处来抵消新错误。
func CheckStoryChanges(tx *sql.Tx, prior map[string]error) error {
	issues, err := StoryIssues(tx)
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

func StoryIssues(tx *sql.Tx) (map[string]error, error) {
	issues, err := archiveIssues(tx)
	if err != nil {
		return nil, err
	}
	gaps, err := KnowledgeGaps(tx, "")
	for _, g := range gaps {
		key := fmt.Sprintf("知情%q", []string{g.Entry, g.From, g.Person, g.When})
		issues[key] = fmt.Errorf("第 %d 章知情人档案无效，请核对人物状态、证据及登场与结束章", g.Position)
	}
	return issues, err
}

// 备份已核对人物与章节存在。旧版允许退场期间知情，保留原记录供作者修正。
func CheckArchivedStory(tx *sql.Tx) error {
	issues, err := archiveIssues(tx)
	if err != nil {
		return err
	}
	for _, issue := range issues {
		return issue
	}
	return nil
}

// 先找当时最新的档案，再判断结束章，避免沿用已被覆盖的旧版本。
// person 为 0 表示关系端点，1 表示参与人，2 表示须有已确认档案的知情人。
const invalidReference = `NOT EXISTS (
	SELECT 1 FROM story_entries h LEFT JOIN sections finish ON finish.id=h.body->>'to'
	WHERE h.id=r.target AND (r.person=0 OR h.body->>'kind'='人物') AND h.chapter=(
		SELECT v.chapter FROM story_entries v JOIN sections c ON c.id=v.chapter
		WHERE v.id=r.target AND c.sort_key<=s.sort_key ORDER BY c.sort_key DESC LIMIT 1)
	AND (r.person<>2 OR (h.stale=0 AND h.body->>'status'='已确认'))
	AND (coalesce(h.body->>'to','')='' OR finish.sort_key>=s.sort_key))`

type KnowledgeGap struct {
	Entry, From, Person, When string
	Position                  int
}

func KnowledgeGaps(db StoryReader, observer string) ([]KnowledgeGap, error) {
	rows, err := db.Query(`WITH refs(id,start,target,chapter,person) AS (
		SELECT e.id,e.chapter,k.key,k.value,2 FROM story_entries e,json_each(e.body,'$.known') k
		WHERE k.key IS NOT NULL AND (?='' OR k.key=?)
	)
	SELECT r.id,r.start,r.target,r.chapter,s.sort_key FROM refs r JOIN sections s ON s.id=r.chapter
	WHERE `+invalidReference, observer, observer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var gaps []KnowledgeGap
	for rows.Next() {
		var g KnowledgeGap
		if err = rows.Scan(&g.Entry, &g.From, &g.Person, &g.When, &g.Position); err != nil {
			return nil, err
		}
		gaps = append(gaps, g)
	}
	return gaps, rows.Err()
}

func archiveIssues(tx *sql.Tx) (map[string]error, error) {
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
	WHERE ` + invalidReference)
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
