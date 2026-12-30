package ai

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
)

// ponytail: 只比较字面重合，语义相似仍交由作者判断。
func repeatedLines(source, candidate string) []int {
	const width = 8
	normalize := func(text string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				return r
			}
			return -1
		}, text)
	}
	paragraphs := make(map[string]bool)
	windows := make(map[[width]rune]bool)
	for line := range strings.SplitSeq(source, "\n") {
		key := normalize(line)
		paragraphs[key] = true
		chars := []rune(key)
		for i := width; i <= len(chars); i++ {
			windows[[width]rune(chars[i-width:i])] = true
		}
	}
	var repeated []int
nextLine:
	for n, line := range strings.Split(strings.TrimSpace(candidate), "\n") {
		key := normalize(line)
		if key == "" {
			continue
		}
		if paragraphs[key] {
			repeated = append(repeated, n)
			continue
		}
		chars := []rune(key)
		for i := 0; i+width <= len(chars); i++ {
			part := [width]rune(chars[i:])
			if windows[part] {
				repeated = append(repeated, n)
				continue nextLine
			}
			// 允许续写中间多一个字，如“找到船票”变为“找到了船票”。
			if i+width < len(chars) {
				for j := width - 1; j > 0; j-- {
					part[j] = chars[i+j+1]
					if windows[part] {
						repeated = append(repeated, n)
						continue nextLine
					}
				}
			}
		}
	}
	return repeated
}

type CandidatePreview struct {
	revisionImpact
	Start int      `json:"start"`
	End   int      `json:"end"`
	Lines []string `json:"lines"`
}

// 仅返回当前稿 [start,end) 的替换内容，保留两处改动之间未勾选的原段。
func (a *AI) PreviewCandidate(project, id string, base int, selected []int) (CandidatePreview, error) {
	var out CandidatePreview
	r, err := a.GetRun(project, id)
	if err != nil {
		return out, err
	}
	if project != a.Store.ActiveProject() || r.Request.ProjectID != project || r.ID != id {
		return out, errors.New("候选记录与作品不符")
	}
	db, err := a.Store.Project(project)
	if err != nil {
		return out, err
	}
	tx, err := db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	c, err := creation.ChapterRow(tx, r.Request.ChapterID)
	if err != nil {
		return out, err
	}
	if c.Version != base {
		return out, errors.New("REV_CONFLICT 章节已更新，请重新对比")
	}
	next, err := CandidateBlocks(r, c, selected)
	if err != nil {
		return out, err
	}
	if _, _, err = store.EncodeBlocks(next); err != nil {
		return out, err
	}
	old := c.Blocks
	start, end, last := 0, len(old), len(next)
	for start < min(end, last) && old[start] == next[start] {
		start++
	}
	for min(end, last) > start && old[end-1] == next[last-1] {
		end--
		last--
	}
	lines := make([]string, last-start)
	for i, b := range next[start:last] {
		lines[i] = b.Text
	}
	out.Start, out.End, out.Lines = start, end, lines
	if start != end || len(lines) > 0 {
		out.revisionImpact, err = changeDependencies(tx, c, r, selected)
	}
	return out, err
}

func CandidateBlocks(r AIRun, c creation.Chapter, selected []int) ([]store.Block, error) {
	q := r.Request
	bad := errors.New("候选稿或所选段落无效")
	if len(selected) == 0 || !models.HasVisibleText(r.Text) || r.Status != "completed" || r.Applied != 0 || q.Task != "续写" && q.Task != "改写" && q.Task != "润色" {
		return nil, bad
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(r.Text, "\r\n", "\n")), "\n")
	keep := map[int]bool{}
	for _, n := range selected {
		if _, rejected := slices.BinarySearch(r.Rejected, n); rejected {
			return nil, errors.New("所选段落已拒绝，请重新选择")
		}
		if n < 0 || n >= len(lines) || keep[n] {
			return nil, bad
		}
		keep[n] = true
	}
	b := c.Blocks
	i, j, from, to := len(b)-1, len(b)-1, 0, 0
	if s := q.Selection; s != nil {
		if c.Version == q.Version {
			var err error
			i, j, from, to, err = s.Locate(b)
			if err != nil {
				return nil, err
			}
		} else if s.First != s.Last {
			// 跨段选区从首段末尾反推起点，末段偏移不变。再核对首尾标识与完整原文。
			i = slices.IndexFunc(b, func(part store.Block) bool { return part.ID == s.First })
			head, _, multiline := strings.Cut(s.Text, "\n")
			if i < 0 || !multiline || !strings.HasSuffix(b[i].Text, head) {
				return nil, errors.New("REV_CONFLICT 原选区起点已变化，请重新选择")
			}
			moved := *s
			moved.From = 0
			for _, ch := range strings.TrimSuffix(b[i].Text, head) {
				moved.From += utf16.RuneLen(ch)
			}
			var err error
			i, j, from, to, err = moved.Locate(b)
			if err != nil {
				return nil, err
			}
		} else {
			// 即使原位置仍命中，也可能是作者刚插入的同一段文字。
			i = slices.IndexFunc(b, func(part store.Block) bool { return part.ID == s.First })
			if i < 0 || s.Text == "" {
				return nil, errors.New("REV_CONFLICT 旧选区已移除，请重新选择")
			}
			from = strings.Index(b[i].Text, s.Text)
			if from < 0 || from != strings.LastIndex(b[i].Text, s.Text) {
				return nil, errors.New("REV_CONFLICT 原文已变化或在原段中出现多次，请重新选择")
			}
			j, to = i, from+len(s.Text)
		}
	} else if q.Task != "续写" {
		return nil, bad
	}
	var next []store.Block
	if q.Task == "续写" {
		if !slices.ContainsFunc(selected, func(n int) bool { return models.HasVisibleText(lines[n]) }) {
			return nil, errors.New("请至少选择一段含可见文字的续写稿")
		}
		idx := j + 1
		if q.Selection != nil && to < len(b[j].Text) {
			b = append(b[:j+1:j+1], append([]store.Block{{ID: store.NewID(), Text: b[j].Text[to:]}}, b[j+1:]...)...)
			b[j].Text = b[j].Text[:to]
		}
		for n, line := range lines {
			if keep[n] {
				next = append(next, store.Block{ID: store.NewID(), Text: line})
			}
		}
		return append(b[:idx:idx], append(next, b[idx:]...)...), nil
	}
	if len(lines) != j-i+1 && len(keep) != len(lines) {
		return nil, errors.New("候选与原文段数不同，请整组选取")
	}
	if len(lines) == j-i+1 {
		original := strings.Split(q.Selection.Text, "\n")
		for n := range keep {
			if !models.HasVisibleText(lines[n]) && (n >= len(original) || models.HasVisibleText(original[n])) {
				return nil, fmt.Errorf("第 %d 段候选为空白，请取消勾选以保留原文", n+1)
			}
		}
	}
	lines[0] = b[i].Text[:from] + lines[0]
	lines[len(lines)-1] += b[j].Text[to:]
	if len(keep) == len(lines) {
		next = matchEditedBlocks(b[i:j+1], lines)
	} else {
		// 未采纳的段落不能参与相邻改稿的标识匹配。
		for n := 0; n < len(lines); {
			if !keep[n] {
				next = append(next, b[i+n])
				n++
				continue
			}
			start := n
			for keep[n] {
				n++
			}
			next = append(next, matchEditedBlocks(b[i+start:i+n], lines[start:n])...)
		}
	}
	return append(b[:i:i], append(next, b[j+1:]...)...), nil
}

// 与编辑器 editBlocks 一致，先保留首尾与唯一原段，只有一对一的空隙能沿用旧标识。
func matchEditedBlocks(old []store.Block, lines []string) []store.Block {
	out := make([]store.Block, len(lines))
	left, last, end := 0, len(old), len(lines)
	for left < min(last, end) && old[left].Text == lines[left] {
		out[left] = old[left]
		left++
	}
	for last > left && end > left && old[last-1].Text == lines[end-1] {
		last--
		end--
		out[end] = old[last]
	}
	positions := map[string]int{}
	for i := left; i < last; i++ {
		text := old[i].Text
		if _, ok := positions[text]; ok {
			positions[text] = -1
		} else {
			positions[text] = i
		}
	}
	counts := map[string]int{}
	for _, text := range lines[left:end] {
		counts[text]++
	}
	prev, anchor := left-1, left-1
	for i := left; i <= end; i++ {
		j := last
		if i < end {
			text := lines[i]
			pos, ok := positions[text]
			if !ok || pos < 0 || counts[text] != 1 {
				out[i].Text = text
				continue
			}
			j = pos
			out[i] = old[j]
		}
		if i == prev+2 && j == anchor+2 {
			b := old[anchor+1]
			if positions[b.Text] < 0 || counts[b.Text] != 1 {
				out[i-1].ID = b.ID
			}
		}
		prev, anchor = i, j
	}
	for i := left; i < end; i++ {
		if out[i].ID == "" {
			out[i].ID = store.NewID()
		}
	}
	return out
}

type UndoPart struct {
	Number  int           `json:"number"`
	Remove  []store.Block `json:"remove"`
	Restore []store.Block `json:"restore"`
}

type UndoImpact struct {
	revisionImpact
	Version  int           `json:"version"`
	Changes  []UndoPart    `json:"changes"`
	Conflict string        `json:"conflict"`
	Blocks   []store.Block `json:"-"`
}

type revisionImpact struct {
	Snapshot  string `json:"snapshot"`
	Entries   int    `json:"entries"`
	Summaries int    `json:"summaries"`
	Locked    int    `json:"locked"`
	dependent bool
}

// 等长替换可以逐段撤销。合段、拆段与续写须能完整定位采纳的连续区间。
func InverseEdit(before, applied, current []store.Block) UndoImpact {
	var out UndoImpact
	pos := make(map[string]int, len(current))
	for i, b := range current {
		pos[b.ID] = i
	}
	cursor := 0
	replace := func(start int, remove, restore []store.Block) bool {
		i, ok := pos[remove[0].ID]
		if !ok || i < cursor || len(current)-i < len(remove) || !slices.Equal(current[i:i+len(remove)], remove) {
			out.Conflict = fmt.Sprintf("采纳稿第 %d 段起的内容或位置已变化，无法安全撤销。", start+1)
			return false
		}
		out.Changes = append(out.Changes, UndoPart{i + 1, remove, restore})
		out.Blocks = append(out.Blocks, current[cursor:i]...)
		out.Blocks = append(out.Blocks, restore...)
		cursor = i + len(remove)
		return true
	}
	if len(before) == len(applied) {
		for i, b := range applied {
			if b != before[i] && !replace(i, applied[i:i+1], before[i:i+1]) {
				return out
			}
		}
	} else {
		start, m, n := 0, len(before), len(applied)
		for start < min(m, n) && before[start] == applied[start] {
			start++
		}
		for min(m, n) > start && before[m-1] == applied[n-1] {
			m--
			n--
		}
		// 合段后可能只少了若干原段，使用左侧未变段落作锚点。
		if start == n && start > 0 {
			start--
		}
		if start == 0 && n == 0 && len(applied) > 0 {
			if pos[applied[0].ID] != 0 {
				out.Conflict = "合段起点已变化，无法定位原段。"
				return out
			}
			m++
			n++
		}
		if start == n {
			out.Conflict = "缺少恢复原段所需的定位信息。"
			return out
		}
		if !replace(start, applied[start:n], before[start:m]) {
			return out
		}
		if m > n && (n == len(applied) && cursor != len(current) || n < len(applied) && (cursor == len(current) || current[cursor].ID != applied[n].ID)) {
			out.Conflict = "合段边界已变化，无法确定原段的恢复位置。"
			return out
		}
	}
	out.Blocks = append(out.Blocks, current[cursor:]...)
	if _, _, err := store.EncodeBlocks(out.Blocks); err != nil {
		out.Conflict = "撤销后段落标识重复或正文超出限制。"
	}
	return out
}

func undoPlan(tx *sql.Tx, c creation.Chapter, r AIRun, before string) (UndoImpact, error) {
	if r.Applied <= 0 || r.Applied > c.Version || r.Undone || r.Status != "completed" {
		return UndoImpact{}, errors.New("当前记录无法撤销")
	}
	var raw string
	if err := tx.QueryRow("SELECT blocks_json FROM revisions WHERE chapter_id=? AND version=? AND source=?", c.ID, r.Applied, "AI 采纳 · "+r.Request.Task).Scan(&raw); err != nil {
		return UndoImpact{}, errors.New("未找到采纳修订，请查看版本历史")
	}
	applied, err := store.DecodeBlocks(raw, nil)
	if err != nil {
		return UndoImpact{}, err
	}
	original, err := store.DecodeBlocks(before, nil)
	if err != nil {
		return UndoImpact{}, errors.New("缺少完整的采纳记录")
	}
	out := InverseEdit(original, applied, c.Blocks)
	out.Version = c.Version
	if len(out.Changes) == 0 || out.Conflict != "" {
		return out, nil
	}
	out.revisionImpact, err = changeDependencies(tx, c, r, nil)
	return out, err
}

func changeDependencies(tx *sql.Tx, c creation.Chapter, r AIRun, selected []int) (revisionImpact, error) {
	var out revisionImpact
	// 草稿证据和定稿依赖可能同时命中一份摘要，按行计数并核对内容与锁定状态。
	rows, err := tx.Query(`SELECT 0,chapter,id,0,json_array(chapter,id,revision,body) FROM story_entries
	WHERE stale=0 AND revision IN(SELECT id FROM revisions WHERE chapter_id=?)
	UNION ALL
	SELECT 1,chapter,observer,locked,json_array(chapter,observer,revision,body,locked,updated)
	FROM summaries WHERE stale=0 AND (chapter=? OR `+creation.EvidenceSummaryScope+` OR (chapter,observer) IN(
	SELECT d.chapter,d.observer FROM story_dependencies d JOIN story_finals f ON f.revision=d.revision WHERE f.chapter=?))
	ORDER BY 1,2,3`, c.ID, c.ID, c.ID, c.ID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	hash := sha256.New()
	fmt.Fprintf(hash, "%q %q %d\n", r.Request.ProjectID, r.ID, c.Version)
	if selected != nil {
		fmt.Fprintf(hash, "采纳 %v %q\n", selected, r.Text)
	}
	for rows.Next() {
		var kind, locked int
		var chapter, key, record string
		if err = rows.Scan(&kind, &chapter, &key, &locked, &record); err != nil {
			return revisionImpact{}, err
		}
		fmt.Fprintf(hash, "%d%s\n", kind, record)
		if kind == 0 {
			out.Entries++
		} else {
			out.Summaries++
			out.Locked += locked
		}
	}
	out.dependent = out.Entries+out.Summaries > 0
	out.Snapshot = fmt.Sprintf("%x", hash.Sum(nil))
	if r.Request.Observer != "作者" {
		out.Entries, out.Summaries, out.Locked = 0, 0, 0
	}
	return out, rows.Err()
}

func (a *AI) PreviewUndoChange(project, id string) (UndoImpact, error) {
	db, err := a.Store.Project(project)
	if err != nil {
		return UndoImpact{}, err
	}
	tx, err := db.Begin()
	if err != nil {
		return UndoImpact{}, err
	}
	defer tx.Rollback()
	var raw, before string
	var r AIRun
	if err = tx.QueryRow("SELECT data,coalesce(before_json,'') FROM ai_runs WHERE id=?", id).Scan(&raw, &before); err != nil {
		return UndoImpact{}, err
	}
	if json.Unmarshal([]byte(raw), &r) != nil || r.Request.ProjectID != project {
		return UndoImpact{}, errors.New("采纳记录无效")
	}
	c, err := creation.ChapterRow(tx, r.Request.ChapterID)
	if err != nil {
		return UndoImpact{}, err
	}
	return undoPlan(tx, c, r, before)
}

func (a *AI) UndoChangeAt(project, id string, base int, snapshot, op string) (creation.Chapter, error) {
	if base <= 0 {
		return creation.Chapter{}, errors.New("请重新预览撤销影响")
	}
	return a.reviewChange(project, id, base, nil, op, true, snapshot, "", nil)
}

func (a *AI) RejectCandidate(project, id string, selected []int) error {
	db, err := a.Store.Project(project)
	if err != nil {
		return err
	}
	tx, err := store.BeginEdit(db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var r AIRun
	var data string
	if err = tx.QueryRow("SELECT data FROM ai_runs WHERE id=? AND (SELECT status FROM project_meta)='在写'", id).Scan(&data); err != nil {
		return err
	}
	if err = json.Unmarshal([]byte(data), &r); err != nil {
		return err
	}
	if len(selected) == 0 || r.Request.ProjectID != project || r.Applied != 0 || r.InOutline || r.Status != "completed" && r.Status != "rejected" {
		return errors.New("此候选稿不能拒绝")
	}
	switch r.Request.Task {
	case "改写", "续写", "润色", "剧情推演":
	default:
		return errors.New("请选择改稿或推演候选")
	}
	count := strings.Count(strings.TrimSpace(r.Text), "\n") + 1
	for _, index := range selected {
		if index < 0 || index >= count {
			return errors.New("请选择有效的候选段落")
		}
	}
	r.Rejected = append(r.Rejected, selected...)
	slices.Sort(r.Rejected)
	r.Rejected = slices.Compact(r.Rejected)
	if (r.Request.Task == "改写" || r.Request.Task == "润色") && len(r.Rejected) < count &&
		(r.Request.Selection == nil || strings.Count(r.Request.Selection.Text, "\n")+1 != count) {
		return errors.New("候选与原文段数不同，请整组拒绝或采纳")
	}
	if len(r.Rejected) == count {
		r.Status = "rejected"
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE ai_runs SET data=? WHERE id=?", string(raw), id); err != nil {
		return err
	}
	return tx.Commit()
}

// 只核对生成时选用的上下文，正文版本与素材授权仍单独检查。
func changedScope(tx *sql.Tx, r AIRun, c creation.Chapter) (string, error) {
	if r.Scope == "" && !r.Request.History {
		return "", nil // 早期候选没有上下文记录。
	}
	q := r.Request
	data := map[string]string{}
	if err := addPlans(tx, q, c, data); err != nil {
		return "", err
	}
	story, entries, err := readContext(tx, c.ID, q.Observer, true, q.Recall)
	if err != nil {
		return "", err
	}
	_, facts, err := memory.RelatedFacts(entries, c.ID, "")
	if err != nil {
		return "", err
	}
	scope := memory.ContextScope(story, facts, data)
	changes, err := historyChanges(tx, r)
	if err != nil {
		return "", err
	}
	if changes != "" {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(r.ID+scope+changes))), nil
	}
	if scope == r.Scope {
		return "", nil
	}
	return scope, nil
}

func (a *AI) PreviewChangeScope(project, id string) (string, error) {
	r, err := a.GetRun(project, id)
	if err != nil {
		return "", err
	}
	db, err := a.Store.Project(project)
	if err != nil {
		return "", err
	}
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	c, err := creation.ChapterRow(tx, r.Request.ChapterID)
	if err != nil {
		return "", err
	}
	return changedScope(tx, r, c)
}

func (a *AI) ApplyChangeAt(project, id string, base int, selected []int, op, scope string) (creation.Chapter, error) {
	return a.reviewChange(project, id, base, selected, op, false, scope, "", nil)
}

func (a *AI) ApplyPreviewedChange(project, id string, base int, selected []int, op, scope, preview string) (creation.Chapter, error) {
	if len(preview) != 64 || len(selected) == 0 {
		return creation.Chapter{}, errors.New("请重新预览采纳结果")
	}
	return a.reviewChange(project, id, base, selected, op, false, scope, preview, nil)
}

func (a *AI) ApplyChange(project, id string, base int, selected []int, op string) (creation.Chapter, error) {
	return a.ApplyChangeAt(project, id, base, selected, op, "")
}

func (a *AI) UndoChange(project, id, op string) (creation.Chapter, error) {
	return a.reviewChange(project, id, 0, nil, op, true, "", "", nil)
}

func (a *AI) ApplyOutline(project, id string, base int, draft creation.OutlineDraft, op, scope string) error {
	_, err := a.reviewChange(project, id, base, nil, op, false, scope, "", &draft)
	return err
}

func (a *AI) reviewChange(project, id string, base int, selected []int, op string, undo bool, snapshot, preview string, draft *creation.OutlineDraft) (c creation.Chapter, e error) {
	db, e := a.Store.Project(project)
	if e != nil {
		return
	}
	tx, e := store.BeginEdit(db)
	if e != nil {
		return
	}
	defer tx.Rollback()
	var raw, before, applied, undone string
	var r AIRun
	if e = tx.QueryRow(`SELECT data,coalesce(before_json,''),coalesce(apply_op,''),coalesce(undo_op,'') FROM ai_runs WHERE id=?`, id).Scan(&raw, &before, &applied, &undone); e != nil {
		return
	}
	if e = json.Unmarshal([]byte(raw), &r); e != nil {
		return
	}
	if op == "" || len(op) > 256 || r.Status != "completed" || r.Request.ProjectID != project {
		return c, errors.New("无法处理此候选稿")
	}
	// 采纳、推演和撤销共用作品内的事务回执。旧版仅存操作号，不能证明两次请求一致。
	request := []any{id, base, selected, undo, snapshot}
	if preview != "" {
		request = append(request, preview)
	}
	if draft != nil {
		if r.Request.Task != "大纲规划" || r.Request.Observer != "作者" || len(r.Rejected) > 0 || len(draft.Chapters) > 30 {
			return c, errors.New("请选择有效的作者规划稿，最多三十章")
		}
		request = append(request, draft)
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return c, err
	}
	var previous, result string
	err = tx.QueryRow("SELECT request,result FROM story_receipts WHERE operation=?", op).Scan(&previous, &result)
	if err == nil {
		if previous != string(payload) {
			return c, errors.New("操作号已用于其他改稿请求，请刷新后重新确认")
		}
		err = json.Unmarshal([]byte(result), &c)
		return c, err
	}
	if err != sql.ErrNoRows {
		return c, err
	}
	if applied == op || undone == op {
		return c, errors.New("缺少原操作回执，请刷新后核对版本")
	}
	commit := func() error {
		body, err := json.Marshal(c)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO story_receipts VALUES(?,?,?)", op, string(payload), string(body)); err != nil {
			return err
		}
		if r.Request.Task == "剧情推演" || draft != nil {
			return store.CommitEdit(tx)
		}
		return tx.Commit()
	}
	c, e = creation.ChapterRow(tx, r.Request.ChapterID)
	if e != nil {
		return
	}
	source := "AI 采纳 · " + r.Request.Task
	var blocks []store.Block
	if undo {
		legacy := base == 0
		if legacy {
			base = r.Applied
		}
		if base != c.Version {
			return c, errors.New("REV_CONFLICT 已有后续编辑，请重新预览撤销影响")
		}
		plan, err := undoPlan(tx, c, r, before)
		if err != nil {
			return c, err
		}
		if plan.Conflict != "" {
			return c, errors.New("REV_CONFLICT " + plan.Conflict)
		}
		if legacy && plan.dependent || !legacy && plan.Snapshot != snapshot {
			return c, errors.New("REV_CONFLICT 关联记录或摘要已变化，请重新确认撤销影响")
		}
		blocks = plan.Blocks
		source = "撤销 AI 采纳"
		undone = op
		r.Undone = true
	} else {
		if base != c.Version {
			return c, errors.New("REV_CONFLICT 章节已更新，请重新对比")
		}
		if preview != "" {
			impact, err := changeDependencies(tx, c, r, selected)
			if err != nil {
				return c, err
			}
			if impact.Snapshot != preview {
				return c, errors.New("IMPACT_CHANGED 选段、关联记录或摘要已变化，请重新核对采纳结果")
			}
		}
		scope, err := changedScope(tx, r, c)
		if err != nil {
			return c, err
		}
		if scope != snapshot {
			return c, errors.New("CONTEXT_CHANGED 创作上下文已变化，请重新核对候选稿")
		}
		// 正文与章纲都可能随作品导出，须在同一事务中核验每张卡的全部来源。
		for _, ref := range r.Request.Refs {
			var allowed bool
			e = tx.QueryRow(`SELECT count(*)>0 AND count(*)=sum(CASE WHEN `+library.LocalRights+`
 AND json_extract(g.rights,'$.destination')=? AND json_extract(g.rights,'$.export')=1 THEN 1 ELSE 0 END)
 FROM notes n JOIN note_sources s ON n.id=s.note_id LEFT JOIN grants g ON g.source_id=s.source_id
 WHERE n.id=?`, library.LibraryToday(), r.Destination, ref).Scan(&allowed)
			if e != nil {
				return
			}
			if !allowed || r.Destination == "" {
				return c, errors.New("SCOPE_DENIED 素材授权已失效或不允许导出，无法采纳到正文或章纲")
			}
		}
		if draft != nil {
			if applied != "" || r.InOutline {
				return c, errors.New("这份规划已采纳，请查看大纲与目录")
			}
			if e = creation.AppendOutline(tx, *draft); e != nil {
				return c, e
			}
		} else if r.Request.Task == "剧情推演" {
			lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(r.Text, "\r\n", "\n")), "\n")
			if applied != "" || len(selected) != 1 || selected[0] < 0 || selected[0] >= len(lines) || !models.HasVisibleText(lines[selected[0]]) {
				return c, errors.New("请选取一个尚未采纳的分支")
			}
			if slices.Contains(r.Rejected, selected[0]) {
				return c, errors.New("所选分支已拒绝，请重新选择")
			}
			if c.Outline != "" {
				c.Outline += "\n"
			}
			c.Outline += "【待审推演】" + lines[selected[0]]
			if len(c.Outline) > 1000000 {
				return c, errors.New("章纲过长")
			}
			if e = tx.QueryRow("UPDATE sections SET outline=? WHERE id=? AND (SELECT status FROM project_meta)='在写' RETURNING id", c.Outline, c.ID).Scan(&c.ID); e != nil {
				return
			}
		}
		if draft != nil || r.Request.Task == "剧情推演" {
			if _, e = tx.Exec("UPDATE ai_runs SET apply_op=?,data=json_set(data,'$.inOutline',json('true')) WHERE id=?", op, id); e != nil {
				return
			}
			return c, commit()
		}
		b, _ := json.Marshal(c.Blocks)
		before = string(b)
		blocks, e = CandidateBlocks(r, c, selected)
		if e != nil {
			return
		}
		if slices.Equal(c.Blocks, blocks) {
			return c, errors.New("所选内容与当前稿相同，无需采纳")
		}
		applied = op
		r.Applied = base + 1
		r.Accepted = slices.Clone(selected)
		slices.Sort(r.Accepted)
	}
	c, e = creation.SaveTx(tx, c.ID, base, blocks, op, source)
	if e != nil {
		return
	}
	data, _ := json.Marshal(r)
	if _, e = tx.Exec("UPDATE ai_runs SET data=?,before_json=?,apply_op=?,undo_op=? WHERE id=?", string(data), before, applied, undone, id); e != nil {
		return
	}
	return c, commit()
}
