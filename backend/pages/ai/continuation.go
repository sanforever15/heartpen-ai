package ai

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
)

type PassageMatch struct {
	Source   string `json:"source"`
	Text     string `json:"text"`
	Line     int    `json:"line"`
	ClueKey  string `json:"clueKey,omitempty"`
	ClueName string `json:"clueName,omitempty"`
}

type ContinuationReport struct {
	Reminders   []PassageMatch `json:"reminders"`
	NoReference bool           `json:"noReference"`
	Outline     []PassageMatch `json:"outline"`
	Tasks       []PassageMatch `json:"tasks"`
	Repeats     []PassageMatch `json:"repeats"`
	Semantic    bool           `json:"semantic"`
	Clipped     bool           `json:"clipped"`
	Chapters    int            `json:"chapters"`
}

// 只读当前作品的作者稿，检查结果不写入设定、摘要或对话。
func (a *AI) CheckContinuation(project, id string) (ContinuationReport, error) {
	out := ContinuationReport{Outline: []PassageMatch{}, Repeats: []PassageMatch{}, Reminders: []PassageMatch{}}
	r, err := a.GetRun(project, id)
	if err != nil {
		return out, err
	}
	q := r.Request
	if project != a.Store.ActiveProject() || q.ProjectID != project || q.Observer != "作者" || q.Task != "续写" || r.Status != "completed" || r.Applied != 0 {
		return out, errors.New("只能检查当前作品中待采纳的作者续写稿")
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
	c, err := creation.ChapterRow(tx, q.ChapterID)
	if err != nil {
		return out, err
	}
	if c.Version != q.Version {
		return out, errors.New("正文已变化，请重新生成续写稿后再检查")
	}

	// ponytail: 单次最多 80 个参考片段和 64 个候选片段，超出后提示作者分段审阅。
	parts := func(text string, limit int) []string {
		var result []string
		for _, s := range strings.FieldsFunc(text, func(c rune) bool { return strings.ContainsRune("。！？；;\n", c) }) {
			if !models.HasVisibleText(s) {
				continue
			}
			if len(result) == limit {
				out.Clipped = true
				break
			}
			chars := []rune(strings.TrimSpace(s))
			if len(chars) > 240 {
				chars = chars[:240]
				out.Clipped = true
			}
			result = append(result, string(chars))
		}
		return result
	}
	refs := parts(c.Outline, 16)
	outlineCount := len(refs)
	out.Tasks = []PassageMatch{}
	if ok, err := creation.HasPlans(tx); err != nil {
		return out, err
	} else if ok {
		var scene string
		if err = tx.QueryRow("SELECT coalesce((SELECT body FROM writing_plans WHERE scope=?),'')", "场景/"+c.ID).Scan(&scene); err != nil {
			return out, err
		}
		for line := range strings.SplitSeq(scene, "\n") {
			task, found := strings.CutPrefix(line, "- [ ] ")
			task = strings.TrimSpace(task)
			if !found || !models.HasVisibleText(task) {
				continue
			}
			if len(refs)-outlineCount == 16 {
				out.Clipped = true
				break
			}
			chars := []rune(task)
			if len(chars) > 240 {
				task = string(chars[:240])
				out.Clipped = true
			}
			refs = append(refs, task)
		}
	}
	planCount := len(refs)
	var sources []string
	add := func(name, text string) {
		for _, s := range parts(text, 8) {
			refs = append(refs, s)
			sources = append(sources, name)
		}
	}
	if q.Selection != nil {
		add("原选区", q.Selection.Text)
	} else {
		add("本章末段", lastParagraph(c.Blocks))
	}
	rows, err := tx.Query(`SELECT s.title,m.body FROM summaries m JOIN story_finals f ON f.chapter=m.chapter AND f.revision=m.revision
	 JOIN sections s ON s.id=m.chapter WHERE m.observer='作者' AND m.stale=0 AND f.stale=0
	 AND s.sort_key<(SELECT sort_key FROM sections WHERE id=?) ORDER BY s.sort_key DESC LIMIT 5`, c.ID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var title, text string
		if err = rows.Scan(&title, &text); err != nil {
			return out, err
		}
		add(title, text)
		out.Chapters++
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	var lines []string
	var numbers, remaining []int
	for n, line := range strings.Split(strings.TrimSpace(r.Text), "\n") {
		if _, rejected := slices.BinarySearch(r.Rejected, n); rejected {
			continue
		}
		remaining = append(remaining, n)
		for _, s := range parts(line, 64-len(lines)) {
			lines = append(lines, s)
			numbers = append(numbers, n)
		}
	}
	if len(lines) == 0 {
		return out, errors.New("暂无可检查的候选段落")
	}
	entries, err := store.StorySnapshot(tx, c.ID, "作者")
	if err != nil {
		return out, err
	}
	order, err := store.StoryOrder(tx)
	if err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	out.Reminders, err = continuationReminders(c, r, remaining, entries, order)
	if err != nil {
		return out, err
	}
	if len(refs) == 0 {
		out.NoReference = true
		return out, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return out, err
	}
	scores, err := library.PassageScores(a.Store.Ctx, filepath.Join(filepath.Dir(exe), "向量模型"), refs, lines)
	out.Semantic = err == nil
	planMin, repeatMin := 0.73, 0.80
	if !out.Semantic {
		scores = library.WordScores(refs, lines)
		planMin, repeatMin = 0.35, 0.65
	}
	for i, text := range refs[:planCount] {
		match := PassageMatch{Text: text, Line: -1}
		best := planMin
		for j, score := range scores[i] {
			if score >= best {
				best, match.Line = score, numbers[j]
			}
		}
		if i < outlineCount {
			out.Outline = append(out.Outline, match)
		} else {
			out.Tasks = append(out.Tasks, match)
		}
	}
	best := make(map[int]float64)
	for j, n := range numbers {
		for k, source := range sources {
			i := planCount + k
			score := scores[i][j]
			if score < repeatMin || score <= best[n] {
				continue
			}
			if best[n] == 0 {
				out.Repeats = append(out.Repeats, PassageMatch{})
			}
			best[n] = score
			out.Repeats[len(out.Repeats)-1] = PassageMatch{Source: source, Text: refs[i], Line: n}
		}
	}
	return out, nil
}

func continuationReminders(c creation.Chapter, r AIRun, remaining []int, entries []store.StoryEntry, order map[string]int) ([]PassageMatch, error) {
	// 与采纳共用插入逻辑，保留原段号供页面定位，不写入草稿。
	blocks, err := CandidateBlocks(r, c, remaining)
	if err != nil {
		return nil, err
	}
	start := len(c.Blocks)
	if s := r.Request.Selection; s != nil {
		start = 1 + slices.IndexFunc(blocks, func(b store.Block) bool { return b.ID == s.Last })
	}
	positions := make(map[string]int, len(remaining))
	for i, n := range remaining {
		positions[blocks[start+i].ID] = n
	}
	return storyReminders(c.ID, blocks, positions, entries, order), nil
}

func storyReminders(chapter string, blocks []store.Block, positions map[string]int, entries []store.StoryEntry, order map[string]int) []PassageMatch {
	result := []PassageMatch{}
	for _, issue := range memory.NarrativeIssues(entries, order, chapter, blocks) {
		n, ok := positions[issue.Block]
		if !ok && len(issue.Evidence) > 0 {
			n, ok = positions[issue.Evidence[0].Block]
		}
		if ok {
			result = append(result, PassageMatch{Source: issue.Category, Text: issue.Reason, Line: n})
		}
	}
	current, missing := order[chapter], "本章未找到同名线索"
	if chapter == "" {
		current, missing = len(order)+1, "已选章纲未提及，请核实是否需要安排回收"
	}
	for _, e := range entries {
		due := order[e.Due]
		if e.Kind != "伏笔" || e.Stale || e.Status != "已确认" || due == 0 || due > current || e.Phase == "回收" || e.Phase == "放弃" {
			continue
		}
		label := "本章到期"
		if due < current {
			label = fmt.Sprintf("已逾期，原计划第 %d 章回收", due)
		}
		n, mention := -1, missing
		for _, b := range blocks {
			if !strings.Contains(b.Text, e.Name) {
				continue
			}
			if line, ok := positions[b.ID]; ok {
				n, mention = line, "候选稿提及，请核实是否回收"
				break
			}
			mention = "正文已提及，请核实是否回收"
		}
		match := PassageMatch{Source: "伏笔", Text: fmt.Sprintf("“%s”%s，%s", e.Name, label, mention), Line: n}
		if chapter == "" {
			match.ClueKey, match.ClueName = creation.CluePlanKey(e), e.Name
		}
		result = append(result, match)
	}
	return result
}
