package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

type WorldImpact struct {
	Chapter string `json:"chapter"`
	Reason  string `json:"reason"`
	Block   string `json:"block"`
}

func (a *App) PreviewWorldChange(p string, e StoryEntry) ([]WorldImpact, error) {
	if !slices.Contains([]string{"国家", "宗门", "地点", "规则", "技能", "境界", "关系", "路线"}, e.Kind) {
		return nil, errors.New("请选择设定或关系")
	}
	db, err := a.project(p)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	order, err := storyOrder(tx)
	if err != nil {
		return nil, err
	}
	entries, err := storySnapshot(tx, e.From, "作者")
	if err != nil {
		return nil, err
	}
	old, _ := storyFind(entries, e.ID)
	if reflect.DeepEqual(old, e) {
		return []WorldImpact{}, nil
	}
	// 在回滚事务里走真实的保存校验，预览不会改变原有版本或证据。
	if err = writeStory(tx, &e); err != nil {
		return nil, err
	}
	start, end := order[e.From], len(order)
	if e.To != "" {
		end = order[e.To]
	}
	if old.ID != "" {
		// 缩短有效期同样会影响原来生效的章节。
		if old.To == "" {
			end = len(order)
		} else {
			end = max(end, order[old.To])
		}
		if e.Name == "习得" && e.Kind == "关系" {
			start = min(start, order[old.From])
		}
	}
	var next string
	err = tx.QueryRow(`SELECT coalesce((SELECT chapter FROM story_entries JOIN sections s ON s.id=chapter
	 WHERE story_entries.id=? AND s.sort_key>(SELECT sort_key FROM sections WHERE id=?) ORDER BY s.sort_key LIMIT 1),'')`, e.ID, e.From).Scan(&next)
	if err != nil {
		return nil, err
	}
	if next != "" {
		end = min(end, order[next]-1)
	}
	// 按章节增量读取名称和关系，避免逐章重建整张图。
	rows, err := tx.Query(`SELECT chapter,id,json_extract(body,'$.name'),coalesce(json_extract(body,'$.left'),''),coalesce(json_extract(body,'$.right'),''),coalesce(json_extract(body,'$.to'),'')
	 FROM story_entries ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	updates := map[string][]StoryEntry{}
	for rows.Next() {
		var v StoryEntry
		if err = rows.Scan(&v.From, &v.ID, &v.Name, &v.Left, &v.Right, &v.To); err != nil {
			return nil, err
		}
		updates[v.From] = append(updates[v.From], v)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows, err = tx.Query("SELECT id,blocks_json,words FROM sections JOIN drafts ON chapter_id=id ORDER BY sort_key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]string{}
	links := map[string]StoryEntry{}
	out := []WorldImpact{}
	for rows.Next() {
		var c, raw string
		var words int
		if err = rows.Scan(&c, &raw, &words); err != nil {
			return nil, err
		}
		if order[c] > end {
			break
		}
		for _, v := range updates[c] {
			names[v.ID] = v.Name
			if v.Left == e.ID || v.Right == e.ID || v.ID == e.ID && v.Left != "" {
				links[v.ID] = v
			} else {
				delete(links, v.ID)
			}
		}
		if order[c] < start {
			continue
		}
		blocks, err := decodeBlocks(raw, &words)
		if err != nil {
			return nil, err
		}
		hit := WorldImpact{Chapter: c}
		var reasons []string
		for _, b := range blocks {
			found := strings.Contains(b.Text, e.Name) || old.Name != "" && strings.Contains(b.Text, old.Name)
			if e.Left != "" {
				found = strings.Contains(b.Text, names[e.Left]) && strings.Contains(b.Text, names[e.Right])
			}
			if found {
				hit.Block = b.ID
				reasons = append(reasons, fmt.Sprintf("正文提及 · %.100s", b.Text))
				break
			}
		}
		for _, r := range links {
			if r.To == "" || order[r.To] >= order[c] {
				reasons = append(reasons, names[r.Left]+" "+r.Name+" "+names[r.Right])
			}
		}
		if len(reasons) == 0 {
			reasons = append(reasons, "生效范围变化")
		}
		slices.Sort(reasons)
		hit.Reason = strings.Join(reasons, " · ")
		out = append(out, hit)
	}
	return out, rows.Err()
}

type PowerResult struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
}

func (a *App) CheckPower(p, c, who, id, scene string) (PowerResult, error) {
	if len(scene) > 65536 {
		return PowerResult{}, errors.New("请缩短场景描述")
	}
	g, err := a.QueryGraph(p, c, who, GraphFilter{})
	if err != nil {
		return PowerResult{}, err
	}
	r, err := storyFind(g.Edges, id)
	if err != nil || r.Kind != "关系" || r.Name != "克制" && r.Layer != "技能克制" || r.Name == "习得" {
		return PowerResult{}, errors.New("当前视角没有该克制规则")
	}
	left, _ := storyFind(g.Nodes, r.Left)
	right, _ := storyFind(g.Nodes, r.Right)
	for _, v := range []StoryEntry{left, right, r} {
		if v.Stale || v.Status != "已确认" {
			return PowerResult{"待补充", "设定未确认或证据过期"}, nil
		}
	}
	// ponytail: 仅归一化晴雨，其余条件使用显式关键词；复杂语义留给作者核实。
	terms := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("、，,；;\n", r) })
	}
	for _, word := range terms(r.Except) {
		if t := strings.TrimSpace(word); t != "" && strings.Contains(scene, t) {
			return PowerResult{"例外", t}, nil
		}
	}
	rain, sun := rainy.MatchString(scene), sunny.MatchString(scene)
	if strings.Contains(scene, "没下雨") || strings.Contains(scene, "不下雨") {
		rain = false
	}
	missing := []string{}
	for _, word := range terms(r.Detail) {
		t := strings.TrimSpace(word)
		if t == "" {
			continue
		}
		if slices.Contains([]string{"雨中", "雨天", "下雨", "仅在雨中生效", "晴天", "无雨", "仅在晴天生效"}, t) {
			if rain == sun {
				missing = append(missing, t)
			} else if rainy.MatchString(t) != rain {
				return PowerResult{"条件不符", t}, nil
			}
			continue
		}
		if !strings.Contains(scene, t) {
			missing = append(missing, t)
		}
	}
	if strings.TrimSpace(r.Detail) == "" || len(terms(r.Detail)) == 0 {
		return PowerResult{"待补充", "请设置克制条件"}, nil
	}
	if len(missing) > 0 {
		return PowerResult{"待补充", strings.Join(missing, "、")}, nil
	}
	return PowerResult{"适用", left.Name + " 克制 " + right.Name}, nil
}

type CharacterMoment struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Detail string        `json:"detail"`
	Status string        `json:"status"`
	Alias  string        `json:"alias"`
	From   string        `json:"from"`
	Proof  StoryEvidence `json:"proof"`
}

type CharacterChange struct {
	Before CharacterMoment `json:"before"`
	After  CharacterMoment `json:"after"`
	Reason string          `json:"reason"`
}

type CharacterGrowth struct {
	Changes   []CharacterChange `json:"changes"`
	Events    []CharacterMoment `json:"events"`
	Relations []CharacterMoment `json:"relations"`
}

func (a *App) CompareCharacter(p, from, to, who, id string) (CharacterGrowth, error) {
	diff := CharacterGrowth{Changes: []CharacterChange{}, Events: []CharacterMoment{}}
	diff.Relations = []CharacterMoment{}
	db, err := a.project(p)
	if err != nil {
		return diff, err
	}
	tx, err := db.Begin()
	if err != nil {
		return diff, err
	}
	defer tx.Rollback()
	order, err := storyOrder(tx)
	if err != nil {
		return diff, err
	}
	if order[from] == 0 || order[from] > order[to] || id == "" {
		return diff, errors.New("请选择人物和先后两个章节")
	}
	moment := func(e StoryEntry, names map[string]string) (CharacterMoment, error) {
		m := CharacterMoment{ID: e.ID, Name: e.Name, Detail: e.Detail, Alias: e.Alias, Status: e.Status, From: e.From}
		if e.Left != "" {
			m.Name = names[e.Left] + " " + e.Name + " " + names[e.Right]
			if e.Both {
				m.Name += "（双向）"
			}
		}
		if who == "作者" && e.Revision != "" {
			m.Proof = StoryEvidence{Block: e.Block, Revision: e.Revision, Stale: e.Stale}
			err := tx.QueryRow(`SELECT chapter_id,json_extract(b.value,'$.text') FROM revisions r,json_each(r.blocks_json) b
			 WHERE r.id=? AND json_extract(b.value,'$.id')=?`, e.Revision, e.Block).Scan(&m.Proof.Chapter, &m.Proof.Text)
			if err != nil {
				return m, err
			}
		}
		return m, nil
	}
	stages := [2]map[string]CharacterMoment{{}, {}}
	keys := []string{}
	for i, chapter := range []string{from, to} {
		items, err := storySnapshot(tx, chapter, who)
		if err != nil {
			return diff, err
		}
		names := map[string]string{}
		skills := map[string]bool{}
		for _, v := range items {
			names[v.ID] = v.Name
			if v.Left == id && v.Name == "习得" && v.Status == "已确认" && !v.Stale {
				skills[v.Right] = true
			}
		}
		for _, v := range items {
			counter := v.Kind == "关系" && (v.Name == "克制" || v.Layer == "技能克制") && v.Name != "习得" && (skills[v.Left] || skills[v.Right])
			if v.ID != id && v.Left != id && v.Right != id && !counter {
				continue
			}
			if v.ID == id && v.Kind != "人物" {
				return diff, errors.New("请选择人物")
			}
			m, err := moment(v, names)
			if err != nil {
				return diff, err
			}
			if _, seen := stages[0][v.ID]; !seen {
				keys = append(keys, v.ID)
			}
			stages[i][v.ID] = m
		}
	}
	if len(keys) == 0 {
		return diff, errors.New("当前视角无可用人物")
	}
	// 只在事件发生或披露的章节查验可见性，保留期间已经结束的经历。
	rows, err := tx.Query(`SELECT body FROM story_entries e JOIN sections s ON e.chapter=s.id
	 WHERE json_extract(body,'$.kind') IN ('事件','关系') AND s.sort_key<=(SELECT sort_key FROM sections WHERE id=?) ORDER BY s.sort_key,e.rowid`, to)
	if err != nil {
		return diff, err
	}
	defer rows.Close()
	candidates := map[string]bool{}
	for rows.Next() {
		var raw string
		var ev StoryEntry
		if err = rows.Scan(&raw); err != nil {
			return diff, err
		}
		if err = json.Unmarshal([]byte(raw), &ev); err != nil {
			return diff, err
		}
		if !slices.Contains(ev.People, id) && ev.Left != id && ev.Right != id {
			continue
		}
		when := ev.From
		disclosed := ev.Known[who]
		if who == "读者" {
			disclosed = ev.Read
		}
		if order[disclosed] > order[when] {
			when = disclosed
		}
		if order[when] > order[from] && order[when] <= order[to] {
			candidates[when] = true
		}
	}
	if err = rows.Err(); err != nil {
		return diff, err
	}
	seen := map[[2]string]bool{}
	for when := range candidates {
		list, err := storySnapshot(tx, when, who)
		if err != nil {
			return diff, err
		}
		names := map[string]string{}
		for _, v := range list {
			names[v.ID] = v.Name
		}
		for _, ev := range list {
			key := [2]string{ev.ID, ev.From}
			relation := ev.Kind == "关系" && (ev.Left == id || ev.Right == id)
			if (!relation && (ev.Kind != "事件" || !slices.Contains(ev.People, id))) || seen[key] || order[ev.From] <= order[from] {
				continue
			}
			m, err := moment(ev, names)
			if err != nil {
				return diff, err
			}
			seen[key] = true
			if relation {
				if ev.To != "" {
					m.Name += fmt.Sprintf("（至第 %d 章）", order[ev.To])
				}
				diff.Relations = append(diff.Relations, m)
				continue
			}
			diff.Events = append(diff.Events, m)
		}
	}
	slices.SortStableFunc(diff.Events, func(a, b CharacterMoment) int { return order[a.From] - order[b.From] })
	slices.SortStableFunc(diff.Relations, func(a, b CharacterMoment) int { return order[a.From] - order[b.From] })
	for _, k := range keys {
		before, after := stages[0][k], stages[1][k]
		if before == after {
			continue
		}
		reason := "记录更新"
		if before.ID == "" {
			reason = "新增可见记录"
		} else if after.ID == "" {
			reason = "已结束或不再可见"
		}
		for _, ev := range diff.Events {
			if ev.Proof.Block != "" && ev.Proof.Block == after.Proof.Block && ev.Proof.Chapter == after.Proof.Chapter {
				reason = "同段事件 · " + ev.Name
				break
			}
			if ev.From == after.From {
				reason = "同章事件 · " + ev.Name
			}
		}
		for line := range strings.SplitSeq(after.Detail, "\n") {
			if _, cause, ok := strings.Cut(line, "变化原因："); ok && strings.TrimSpace(cause) != "" {
				reason = "变化原因 · " + strings.TrimSpace(cause)
				break
			}
		}
		diff.Changes = append(diff.Changes, CharacterChange{before, after, reason})
	}
	return diff, nil
}

type GraphPage struct {
	Choices []GraphChoice `json:"choices,omitempty"`
	Nodes   []StoryEntry  `json:"nodes"`
	Edges   []StoryEntry  `json:"edges"`
	Total   int           `json:"total"`
}

type GraphChoice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Alias string `json:"alias"`
}

func (a *App) GraphChoices(p, c, who string) ([]GraphChoice, error) {
	g, err := a.QueryGraph(p, c, who, GraphFilter{})
	if err != nil {
		return nil, err
	}
	return graphOptions(g.Nodes), nil
}

func graphOptions(nodes []StoryEntry) []GraphChoice {
	options := make([]GraphChoice, 0, len(nodes))
	for _, n := range nodes {
		options = append(options, GraphChoice{n.ID, n.Name, n.Kind, n.Alias})
	}
	return options
}

func (a *App) QueryGraphPage(p, c, who string, f GraphFilter, search string, offset, limit int) (GraphPage, error) {
	page := GraphPage{Nodes: []StoryEntry{}, Edges: []StoryEntry{}}
	if offset < 0 || limit < 1 || limit > 100 || len(search) > 4096 {
		return page, errors.New("分页范围或搜索词无效")
	}
	g, err := a.QueryGraph(p, c, who, f)
	if err != nil {
		return page, err
	}
	search = strings.TrimSpace(search)
	if offset == 0 && search == "" && f.Center == "" && len(f.Layers) == 0 {
		page.Choices = graphOptions(g.Nodes)
	}
	match := func(e StoryEntry) bool {
		return strings.Contains(e.Name, search) || strings.Contains(e.Alias, search) || strings.Contains(e.Detail, search)
	}
	matched, linked, visible := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, n := range g.Nodes {
		matched[n.ID] = match(n)
	}
	// 每条关系和每个独立节点占一项，同页端点只传一次。
	include := func() bool {
		page.Total++
		return page.Total > offset && page.Total-offset <= limit
	}
	for _, r := range g.Edges {
		if !matched[r.Left] && !matched[r.Right] && !match(r) {
			continue
		}
		linked[r.Left], linked[r.Right] = true, true
		if include() {
			page.Edges = append(page.Edges, r)
			visible[r.Left], visible[r.Right] = true, true
		}
	}
	for _, n := range g.Nodes {
		if visible[n.ID] || len(f.Layers) == 0 && !linked[n.ID] && matched[n.ID] && include() {
			page.Nodes = append(page.Nodes, n)
		}
	}
	return page, nil
}
