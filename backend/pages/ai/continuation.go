package ai

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/models"
)

type PassageMatch struct {
	Source string `json:"source"`
	Text   string `json:"text"`
	Line   int    `json:"line"`
}

type ContinuationReport struct {
	Outline  []PassageMatch `json:"outline"`
	Repeats  []PassageMatch `json:"repeats"`
	Semantic bool           `json:"semantic"`
	Clipped  bool           `json:"clipped"`
	Chapters int            `json:"chapters"`
}

// 只读当前作品的作者稿，检查结果不写入设定、摘要或对话。
func (a *AI) CheckContinuation(project, id string) (ContinuationReport, error) {
	out := ContinuationReport{Outline: []PassageMatch{}, Repeats: []PassageMatch{}}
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

	// ponytail: 单次最多 64 个参考片段和 64 个候选片段，超出后提示作者分段审阅。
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
	if err = tx.Commit(); err != nil {
		return out, err
	}
	if len(refs) == 0 {
		return out, errors.New("暂无可对照的章纲、原文或有效前情")
	}
	var lines []string
	var numbers []int
	for n, line := range strings.Split(strings.TrimSpace(r.Text), "\n") {
		if slices.Contains(r.Rejected, n) {
			continue
		}
		for _, s := range parts(line, 64-len(lines)) {
			lines = append(lines, s)
			numbers = append(numbers, n)
		}
	}
	if len(lines) == 0 {
		return out, errors.New("暂无可检查的候选段落")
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
	for i, text := range refs[:outlineCount] {
		match := PassageMatch{Text: text, Line: -1}
		best := planMin
		for j, score := range scores[i] {
			if score >= best {
				best, match.Line = score, numbers[j]
			}
		}
		out.Outline = append(out.Outline, match)
	}
	best := make(map[int]float64)
	for j, n := range numbers {
		for k, source := range sources {
			i := outlineCount + k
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
