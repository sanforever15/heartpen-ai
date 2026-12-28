package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"strings"
	"time"
)

type AISelection struct {
	First string `json:"first"`
	Last  string `json:"last"`
	From  int    `json:"from"`
	To    int    `json:"to"`
	Text  string `json:"text"`
}
type AIRequest struct {
	ProjectID  string       `json:"projectId"`
	ChapterID  string       `json:"chapterId"`
	Version    int          `json:"version"`
	Task       string       `json:"task"`
	ProviderID string       `json:"providerId"`
	Limit      int          `json:"limit"`
	Observer   string       `json:"observer"`
	Selection  *AISelection `json:"selection"`
	Refs       []string     `json:"refs"`
	Text       string       `json:"text"`
	Thread     string       `json:"thread"`
	History    bool         `json:"history"`
	Recall     string       `json:"recall"`
	SkipPlan   bool         `json:"skipPlan,omitempty"`
}
type AIPreview struct {
	ID          string    `json:"id"`
	Token       string    `json:"token"`
	Request     AIRequest `json:"request"`
	Prompt      string    `json:"prompt"`
	Destination string    `json:"destination"`
	Input       int       `json:"input"`
	Cost        *float64  `json:"cost"`
	Currency    string    `json:"currency"`
	expires     time.Time
	Turns       int  `json:"turns"`
	Clipped     bool `json:"clipped"`
	scope       string
}
type AIRun struct {
	Rejected    []int     `json:"rejected,omitempty"`
	InOutline   bool      `json:"inOutline"`
	ID          string    `json:"id"`
	Request     AIRequest `json:"request"`
	Destination string    `json:"destination"`
	Stamp       string    `json:"stamp"`
	Text        string    `json:"text"`
	Status      string    `json:"status"`
	Error       string    `json:"error"`
	Seq         int       `json:"seq"`
	Applied     int       `json:"applied"`
	Undone      bool      `json:"undone"`
	Scope       string    `json:"scope"`
}

func (s *AISelection) locate(blocks []Block) (int, int, int, int, error) {
	i, j := -1, -1
	for k, b := range blocks {
		if b.ID == s.First {
			i = k
		}
		if b.ID == s.Last {
			j = k
		}
	}
	bad := errors.New("REV_CONFLICT 选区已变化，请重新选择")
	if i < 0 || j < i {
		return 0, 0, 0, 0, bad
	}
	from, to := byteAt(blocks[i].Text, s.From), byteAt(blocks[j].Text, s.To)
	if from < 0 || to < 0 || i == j && to <= from {
		return 0, 0, 0, 0, bad
	}
	var parts []string
	for k := i; k <= j; k++ {
		text := blocks[k].Text
		if k == j {
			text = text[:to]
		}
		if k == i {
			text = text[from:]
		}
		parts = append(parts, text)
	}
	if strings.Join(parts, "\n") != s.Text {
		return 0, 0, 0, 0, bad
	}
	return i, j, from, to, nil
}
func (a *App) prompt(q AIRequest, p Provider) (string, error) {
	return a.compose(q, p, &AIPreview{})
}
func lastParagraph(blocks []Block) string {
	for i := len(blocks) - 1; i >= 0; i-- {
		if text := strings.TrimSpace(blocks[i].Text); text != "" {
			return text
		}
	}
	return ""
}

func (a *App) compose(q AIRequest, p Provider, info *AIPreview) (string, error) {
	db, err := a.project(q.ProjectID)
	if err != nil {
		return "", err
	}
	var active bool
	if err = db.QueryRow("SELECT status='在写' FROM project_meta").Scan(&active); err != nil {
		return "", err
	}
	if !active {
		return "", errors.New("请先还原作品再使用 AI 创作")
	}
	if p.Channel == "codex" && q.Limit < 16 {
		return "", errors.New("Codex 输出上限至少为 16 tokens")
	}
	if aiTasks[q.Task] == "" || q.Limit < 1 || q.Limit > 16384 || len(q.Text) > 64000 || len(q.Thread) > 100 || len(q.Refs) > 24 || q.Task == "构思" && strings.TrimSpace(q.Text) == "" {
		return "", errors.New("INVALID_INPUT 请检查任务、指令和输出上限")
	}
	if q.Observer != "作者" && (q.Selection != nil || len(q.Refs) > 0 || q.Task != "构思" && q.Task != "剧情推演") {
		return "", errors.New("SCOPE_DENIED 非作者视角只允许在可见设定内构思或推演")
	}
	c, e := a.readChapter(q.ProjectID, q.ChapterID)
	if e != nil {
		return "", e
	}
	if c.Version != q.Version {
		return "", errors.New("REV_CONFLICT 章节已变化，请重新预览")
	}
	data := map[string]string{}
	if q.Selection != nil {
		if _, _, _, _, e = q.Selection.locate(c.Blocks); e != nil {
			return "", e
		}
		data["选区"] = q.Selection.Text
	} else if q.Task == "润色" || q.Task == "改写" {
		return "", errors.New("请在写作台选择需要修改的内容")
	}
	if q.Task == "续写" && q.Selection == nil {
		data["章末"] = lastParagraph(c.Blocks)
	}
	memory := q.Task == "前情摘要" || q.Task == "一致性检查"
	if q.Observer == "作者" && !memory && !q.SkipPlan {
		if c.Outline != "" {
			data["章纲"] = c.Outline
		}
		if ok, err := hasPlans(db); err != nil {
			return "", err
		} else if ok {
			keys := map[string]string{"总纲": "总纲", "卷/" + c.Volume: "卷纲", "场景/" + c.ID: "场景规划"}
			rows, err := db.Query("SELECT scope,body FROM writing_plans WHERE scope IN ('总纲',?,?)", "卷/"+c.Volume, "场景/"+c.ID)
			if err != nil {
				return "", err
			}
			for rows.Next() {
				var key, body string
				if err = rows.Scan(&key, &body); err != nil {
					rows.Close()
					return "", err
				}
				data[keys[key]] = body
			}
			if err = rows.Err(); err != nil {
				return "", err
			}
		}
		if q.Task == "续写" && q.Selection == nil && data["章末"] == "" {
			var raw string
			err = db.QueryRow(`SELECT r.blocks_json FROM sections s JOIN story_finals f ON s.id=f.chapter AND f.stale=0
				JOIN revisions r ON r.id=f.revision AND r.chapter_id=s.id
				WHERE s.sort_key=(SELECT sort_key-1 FROM sections WHERE id=?)`, c.ID).Scan(&raw)
			if err != nil && err != sql.ErrNoRows {
				return "", err
			}
			if err == nil {
				blocks, err := decodeBlocks(raw, nil)
				if err != nil {
					return "", err
				}
				if end := []rune(lastParagraph(blocks)); len(end) > 0 {
					data["上一章结尾"] = string(end[max(0, len(end)-500):])
				}
			}
		}
	}
	if memory {
		if q.Selection != nil || len(q.Refs) > 0 {
			return "", errors.New("SCOPE_DENIED 智能记忆任务不接受选区或素材卡")
		}
		var body strings.Builder
		for i, b := range c.Blocks {
			fmt.Fprintf(&body, "第%d段 %s\n", i+1, b.Text)
		}
		data["本章全文"] = body.String()
	}
	if q.Recall != "" && (q.Observer != "作者" || memory || len([]rune(q.Recall)) > 64 || strings.TrimSpace(q.Recall) == "") {
		return "", errors.New("SCOPE_DENIED 仅作者可在写作时指定 1 至 64 字的原文检索词")
	}
	story, entries, e := a.contextSnapshot(q.ProjectID, q.ChapterID, q.Observer, !memory, q.Recall)
	if e != nil {
		return "", e
	}
	if len(q.Refs) > 0 {
		refs, e := libraryContext(db, q.Refs, p.URL+" · "+p.Model)
		if e != nil {
			return "", e
		}
		data["参考资料"] = refs
	}
	return a.fitContext(q, p, info, data, story, entries)
}
func (a *App) PreviewContext(q AIRequest) (AIPreview, error) {
	a.models.Lock()
	defer a.models.Unlock()
	var v AIPreview
	p, e := a.provider(q.ProviderID)
	if e != nil {
		return v, e
	}
	if _, e = a.aiKey(p); e != nil {
		return v, e
	}
	prompt, e := a.compose(q, p, &v)
	if e != nil {
		return v, e
	}
	if q.Thread == "" {
		q.Thread = newID()
	}
	for id, prev := range a.models.previews {
		if time.Now().After(prev.expires) {
			delete(a.models.previews, id)
		}
	}
	if len(a.models.previews) >= 64 {
		clear(a.models.previews)
	}
	// ponytail: 暂按字节保守预留，厂商支持预先计数后改用实际输入用量。
	in := len(prompt) + 64
	v.ID, v.Token, v.Request, v.Prompt = newID(), newID(), q, prompt
	v.Destination, v.Input, v.Cost, v.Currency = p.URL+" · "+p.Model, in, p.price(in, q.Limit), p.Currency
	v.expires = time.Now().Add(5 * time.Minute)
	a.models.previews[v.ID] = v
	return v, nil
}

const runSchema = `CREATE TABLE IF NOT EXISTS ai_runs(id TEXT PRIMARY KEY, thread TEXT, chapter TEXT, data TEXT, before_json TEXT, apply_op TEXT, undo_op TEXT);
 CREATE INDEX IF NOT EXISTS ai_thread ON ai_runs(thread);`

func (a *App) runDB(project string) (*sql.DB, error) {
	return a.project(project)
}
func (a *App) StartRun(id, token, op string) (string, error) {
	a.models.Lock()
	defer a.models.Unlock()
	if e := a.initModels(); e != nil {
		return "", e
	}
	if op == "" || len(op) > 128 || len(id) != 32 || len(token) != 32 {
		return "", errors.New("操作号或确认凭据无效")
	}
	// 重载后按操作号去重，计费不明时禁止自动重发。
	var old, run string
	e := a.db.QueryRow("SELECT preview,run FROM model_ops WHERE op=?", op).Scan(&old, &run)
	if e == nil {
		if old != id+token {
			return "", errors.New("操作号已使用")
		}
		return run, nil
	}
	if e != sql.ErrNoRows {
		return "", e
	}
	v, ok := a.models.previews[id]
	expired := errors.New("PREVIEW_EXPIRED 预览已过期，请重新核对")
	if !ok || v.Token != token || time.Now().After(v.expires) {
		return "", expired
	}
	q := v.Request
	db, e := a.runDB(q.ProjectID)
	if e != nil {
		return "", e
	}
	p, e := a.provider(q.ProviderID)
	if e != nil {
		return "", e
	}
	key, e := a.aiKey(p)
	if e != nil {
		return "", e
	}
	prompt, e := a.prompt(q, p)
	if e != nil {
		return "", e
	}
	if prompt != v.Prompt || v.Destination != p.URL+" · "+p.Model {
		return "", expired
	}
	r := AIRun{ID: newID(), Request: q, Destination: v.Destination, Stamp: nowText(), Status: "running", Seq: 1, Scope: v.scope}
	if e = a.reserve(r.ID, q.ProjectID, q.Task, p, v.Input, q.Limit); e != nil {
		return "", e
	}
	data, _ := json.Marshal(r)
	_, e = db.Exec("INSERT INTO ai_runs(id,thread,chapter,data) VALUES(?,?,?,?)", r.ID, q.Thread, q.ChapterID, string(data))
	if e == nil {
		_, e = a.db.Exec("INSERT INTO model_ops VALUES(?,?,?)", op, id+token, r.ID)
	}
	if e != nil {
		db.Exec("DELETE FROM ai_runs WHERE id=?", r.ID)
		a.db.Exec("DELETE FROM model_usage WHERE id=?", r.ID)
		return "", e
	}
	delete(a.models.previews, id)
	ctx, done := a.modelContext(r.ID, 4*time.Minute)
	go func() { defer done(); a.generate(ctx, db, r, p, key, prompt) }()
	return r.ID, nil
}
func (a *App) generate(ctx context.Context, db *sql.DB, r AIRun, p Provider, key, prompt string) {
	emit := func(kind string, data any) {
		if a.ctx != nil && a.ctx.Value("events") != nil {
			runtime.EventsEmit(a.ctx, "run:event", map[string]any{"projectId": r.Request.ProjectID, "runId": r.ID, "seq": r.Seq, "type": kind, "payload": data})
		}
	}
	persist := func() error {
		b, _ := json.Marshal(r)
		_, e := db.Exec("UPDATE ai_runs SET data=? WHERE id=?", string(b), r.ID)
		return e
	}
	emit("started", nil)
	// 出站前再次核验排队期间可能发生变化的授权。
	a.models.Lock()
	fresh, check := a.prompt(r.Request, p)
	if check != nil || fresh != prompt || ctx.Err() != nil {
		r.Seq++
		r.Status, r.Error = "failed", "预览或授权已变化，已阻止发送"
		if ctx.Err() != nil {
			r.Status, r.Error = "cancelled", "已停止，未发送"
		}
		if _, err := a.db.Exec("DELETE FROM model_usage WHERE id=?", r.ID); err != nil {
			r.Error += "，预留费用待核对"
		}
		if persist() != nil {
			r.Error += "，状态保存失败"
		}
		a.models.Unlock()
		emit(r.Status, map[string]string{"error": r.Error})
		return
	}
	a.models.Unlock()
	var checkpoint time.Time
	// CLI 初始化后再核验一次，避免启动期间发生的撤权或修改被忽略。
	allowed := func() bool {
		a.models.Lock()
		defer a.models.Unlock()
		latest, e := a.provider(p.ID)
		if e != nil || !latest.Enabled || latest.URL != p.URL || latest.Model != p.Model || a.offline() {
			return false
		}
		text, e := a.prompt(r.Request, latest)
		return e == nil && text == prompt
	}
	in, out, e := streamModel(ctx, p, key, prompt, r.Request.Limit, allowed, func(chunk string) error {
		a.models.Lock()
		defer a.models.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.Text += chunk
		r.Seq++
		if time.Since(checkpoint) >= 150*time.Millisecond {
			if e := persist(); e != nil {
				return e
			}
			checkpoint = time.Now()
		}
		emit("delta", map[string]string{"text": chunk})
		return nil
	})
	a.models.Lock()
	defer a.models.Unlock()
	if err := a.settle(r.ID, p, in, out); err != nil {
		r.Error = "无法结算，请核对用量"
	}
	r.Seq++
	emit("usage", map[string]int{"input": in, "output": out})
	r.Seq++
	switch {
	case ctx.Err() == context.Canceled:
		r.Status = "cancelled"
		r.Error = "已停止，未完成稿仅供查看"
	case ctx.Err() != nil:
		r.Status = "failed"
		r.Error = "生成超时，重发可能重复计费"
	case e != nil:
		r.Status = "failed"
		r.Error = e.Error()
	default:
		r.Status = "completed"
	}
	if persist() != nil {
		r.Status = "failed"
		r.Error = "结果保存失败，请检查磁盘"
	}
	emit(r.Status, map[string]string{"error": r.Error})
}
func (a *App) CancelRun(project, id string) error {
	a.models.Lock()
	defer a.models.Unlock()
	db, e := a.runDB(project)
	if e != nil {
		return e
	}
	var ok int
	if e = db.QueryRow("SELECT 1 FROM ai_runs WHERE id=?", id).Scan(&ok); e != nil {
		return e
	}
	if cancel := a.models.active[id]; cancel != nil {
		cancel()
	}
	return nil
}
func (a *App) runs(project, where string, args ...any) ([]AIRun, error) {
	a.models.Lock()
	defer a.models.Unlock()
	db, e := a.runDB(project)
	if e != nil {
		return nil, e
	}
	rows, e := db.Query("SELECT data FROM ai_runs "+where, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := []AIRun{}
	for rows.Next() {
		var data string
		var r AIRun
		if e = rows.Scan(&data); e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(data), &r); e != nil {
			return nil, e
		}
		if r.Status == "running" && a.models.active[r.ID] == nil {
			r.Status = "failed"
			r.Error = "上次生成中断，请核对费用，重发可能重复计费"
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
func (a *App) GetRun(project, id string) (AIRun, error) {
	list, e := a.runs(project, "WHERE id=?", id)
	if e != nil {
		return AIRun{}, e
	}
	if len(list) == 0 {
		return AIRun{}, sql.ErrNoRows
	}
	return list[0], nil
}
func (a *App) ListThreads(project string) ([]AIRun, error) {
	return a.runs(project, "WHERE rowid IN (SELECT max(rowid) FROM ai_runs GROUP BY thread) ORDER BY rowid DESC")
}
func (a *App) ReadThread(project, thread string) ([]AIRun, error) {
	return a.runs(project, "WHERE thread=? ORDER BY rowid", thread)
}
func (a *App) ListCandidates(project, chapter string) ([]AIRun, error) {
	return a.runs(project, "WHERE chapter=? AND json_extract(data,'$.status')='completed' ORDER BY rowid DESC", chapter)
}
