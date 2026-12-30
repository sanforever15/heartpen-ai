package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/models"
)

type AI struct {
	Store    *store.State
	Creation *creation.Creation
	Models   *models.Models
}

type AIRun struct {
	ImportedFavorite bool             `json:"importedFavorite,omitempty"`
	FavoriteAt       int64            `json:"favoriteAt,omitempty"`
	Accepted         []int            `json:"accepted,omitempty"`
	Rejected         []int            `json:"rejected,omitempty"`
	Repeated         []int            `json:"repeated,omitempty"`
	InOutline        bool             `json:"inOutline"`
	ID               string           `json:"id"`
	Request          models.AIRequest `json:"request"`
	Destination      string           `json:"destination"`
	Stamp            string           `json:"stamp"`
	Text             string           `json:"text"`
	Status           string           `json:"status"`
	Error            string           `json:"error"`
	Seq              int              `json:"seq"`
	Applied          int              `json:"applied"`
	Undone           bool             `json:"undone"`
	Scope            string           `json:"scope"`
	HistoryIDs       []string         `json:"historyIds"`
}

func (a *AI) StartRun(id, token, op string) (string, error) {
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	if e := models.InitModels(a.Models); e != nil {
		return "", e
	}
	if op == "" || len(op) > 128 || len(id) != 32 || len(token) != 32 {
		return "", errors.New("操作号或确认凭据无效")
	}
	// 重载后按操作号去重，计费不明时禁止自动重发。
	var old, run string
	e := a.Store.DB.QueryRow("SELECT preview,run FROM model_ops WHERE op=?", op).Scan(&old, &run)
	if e == nil {
		if old != id+token {
			return "", errors.New("操作号已使用")
		}
		return run, nil
	}
	if e != sql.ErrNoRows {
		return "", e
	}
	v, ok := a.Models.Jobs.Previews[id]
	expired := errors.New("PREVIEW_EXPIRED 预览已过期，请重新核对")
	if !ok || v.Token != token || time.Now().After(v.Expires) {
		return "", expired
	}
	q := v.Request
	db, e := a.Store.Project(q.ProjectID)
	if e != nil {
		return "", e
	}
	p, e := models.LookupProvider(a.Models, q.ProviderID)
	if e != nil {
		return "", e
	}
	key, e := models.AIKey(a.Models, p)
	if e != nil {
		return "", e
	}
	var current models.AIPreview
	prompt, e := a.compose(q, p, &current)
	if e != nil {
		return "", e
	}
	if prompt != v.Prompt || !slices.Equal(current.HistoryIDs, v.HistoryIDs) || v.Destination != p.URL+" · "+p.Model {
		return "", expired
	}
	r := AIRun{ID: store.NewID(), Request: q, Destination: v.Destination, Stamp: store.NowText(), Status: "running", Seq: 1, Scope: v.Scope, HistoryIDs: v.HistoryIDs}
	if e = models.Reserve(a.Models, r.ID, q.ProjectID, q.Task, p, v.Input, q.Limit); e != nil {
		return "", e
	}
	data, _ := json.Marshal(r)
	_, e = db.Exec("INSERT INTO ai_runs(id,thread,chapter,data) VALUES(?,?,?,?)", r.ID, q.Thread, q.ChapterID, string(data))
	if e == nil {
		_, e = a.Store.DB.Exec("INSERT INTO model_ops VALUES(?,?,?)", op, id+token, r.ID)
	}
	if e != nil {
		db.Exec("DELETE FROM ai_runs WHERE id=?", r.ID)
		a.Store.DB.Exec("DELETE FROM model_usage WHERE id=?", r.ID)
		return "", e
	}
	delete(a.Models.Jobs.Previews, id)
	ctx, done := models.ModelContext(a.Models, r.ID, 4*time.Minute)
	go func() { defer done(); Generate(a, ctx, db, r, p, key, prompt) }()
	return r.ID, nil
}

func Generate(a *AI, ctx context.Context, db *sql.DB, r AIRun, p models.Provider, key, prompt string) {
	emit := func(kind string, data any) {
		if a.Store.Ctx != nil && a.Store.Ctx.Value("events") != nil {
			runtime.EventsEmit(a.Store.Ctx, "run:event", map[string]any{"projectId": r.Request.ProjectID, "runId": r.ID, "seq": r.Seq, "type": kind, "payload": data})
		}
	}
	persist := func() error {
		b, _ := json.Marshal(r)
		_, e := db.Exec("UPDATE ai_runs SET data=? WHERE id=?", string(b), r.ID)
		return e
	}
	emit("started", nil)
	// 出站前再次核验排队期间可能发生变化的授权。
	a.Models.Jobs.Lock()
	var priorText string
	matchesPreview := func(provider models.Provider) bool {
		var current models.AIPreview
		text, err := a.compose(r.Request, provider, &current)
		priorText = current.PriorText
		return err == nil && text == prompt && slices.Equal(current.HistoryIDs, r.HistoryIDs)
	}
	if !matchesPreview(p) || ctx.Err() != nil {
		r.Seq++
		r.Status, r.Error = "failed", "预览或授权已变化，已阻止发送"
		if ctx.Err() != nil {
			r.Status, r.Error = "cancelled", "已停止，未发送"
		}
		if _, err := a.Store.DB.Exec("DELETE FROM model_usage WHERE id=?", r.ID); err != nil {
			r.Error += "，预留费用待核对"
		}
		if persist() != nil {
			r.Error += "，状态保存失败"
		}
		a.Models.Jobs.Unlock()
		emit(r.Status, map[string]string{"error": r.Error})
		return
	}
	a.Models.Jobs.Unlock()
	var checkpoint time.Time
	// CLI 初始化后再核验一次，避免启动期间发生的撤权或修改被忽略。
	allowed := func() bool {
		a.Models.Jobs.Lock()
		defer a.Models.Jobs.Unlock()
		latest, e := models.LookupProvider(a.Models, p.ID)
		if e != nil || !latest.Enabled || latest.URL != p.URL || latest.Model != p.Model || a.Store.Offline() {
			return false
		}
		return matchesPreview(latest)
	}
	if r.Request.Task == "大纲规划" {
		p.OutlineCount = r.Request.PlanCount
	}
	in, out, e := models.StreamModel(ctx, p, key, prompt, r.Request.Limit, allowed, func(chunk string) error {
		a.Models.Jobs.Lock()
		defer a.Models.Jobs.Unlock()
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
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	if err := models.Settle(a.Models, r.ID, p, in, out); err != nil {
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
	case errors.Is(e, models.ErrTruncated):
		r.Status, r.Error = "truncated", e.Error()
	case e != nil:
		r.Status = "failed"
		r.Error = e.Error()
	default:
		r.Status = "completed"
		if priorText != "" {
			r.Repeated = repeatedLines(priorText, r.Text)
		}
	}
	if persist() != nil {
		r.Status = "failed"
		r.Error = "结果保存失败，请检查磁盘"
	}
	emit(r.Status, map[string]string{"error": r.Error})
}

func (a *AI) CancelRun(project, id string) error {
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	db, e := a.Store.Project(project)
	if e != nil {
		return e
	}
	var ok int
	if e = db.QueryRow("SELECT 1 FROM ai_runs WHERE id=?", id).Scan(&ok); e != nil {
		return e
	}
	if cancel := a.Models.Jobs.Active[id]; cancel != nil {
		cancel()
	}
	return nil
}

func (a *AI) runs(project, where string, args ...any) ([]AIRun, error) {
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	db, e := a.Store.Project(project)
	if e != nil {
		return nil, e
	}
	return a.readRunsLocked(db, where, args...)
}

func (a *AI) readRunsLocked(db *sql.DB, where string, args ...any) ([]AIRun, error) {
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
		if r.Status == "running" && a.Models.Jobs.Active[r.ID] == nil {
			r.Status = "failed"
			r.Error = "上次生成中断，请核对费用，重发可能重复计费"
		}
		if r.Status == "completed" && !models.HasVisibleText(r.Text) && r.Applied == 0 {
			r.Status, r.Error = "failed", "模型没有返回有效文本"
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (a *AI) GetRun(project, id string) (AIRun, error) {
	list, e := a.runs(project, "WHERE id=?", id)
	if e != nil {
		return AIRun{}, e
	}
	if len(list) == 0 {
		return AIRun{}, sql.ErrNoRows
	}
	return list[0], nil
}

func (a *AI) ListThreads(project string) ([]AIRun, error) {
	return a.runs(project, "WHERE rowid IN (SELECT max(rowid) FROM ai_runs GROUP BY thread) ORDER BY rowid DESC")
}

func (a *AI) ReadThread(project, thread string) ([]AIRun, error) {
	return a.runs(project, "WHERE thread=? ORDER BY rowid", thread)
}

const chatWhere = ` WHERE (?1='*' OR chapter=?1) AND chapter IN (SELECT id FROM sections)
	AND data->>'$.request.chapterId'=chapter AND data->>'$.request.observer'=?2
	AND thread=data->>'$.request.thread' AND thread<>'' AND data->>'$.request.projectId'=?3`

type ThreadPage struct {
	Items []AIRun `json:"items"`
	Page  int     `json:"page"`
	More  bool    `json:"more"`
}

func (a *AI) ChatThreadForRun(project, chapter, observer, id string) (string, error) {
	if project != a.Store.ActiveProject() || chapter == "" || chapter == "*" || observer == "" || id == "" {
		return "", errors.New("请选择当前作品的章节、视角和对话轮次")
	}
	db, err := a.Store.Project(project)
	if err != nil {
		return "", err
	}
	var thread string
	err = db.QueryRow("SELECT thread FROM ai_runs"+chatWhere+" AND id=?4 AND data->>'$.id'=id",
		chapter, observer, project, id).Scan(&thread)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return thread, err
}

func (a *AI) ReadThreadPage(project, chapter, observer, thread, focus string, page int) (ThreadPage, error) {
	const size = 30
	const where = chatWhere + " AND thread=?4"
	var out ThreadPage
	if project != a.Store.ActiveProject() || chapter == "" || chapter == "*" || observer == "" || thread == "" ||
		page < 0 || page > math.MaxInt/size || focus != "" && page != 0 {
		return out, errors.New("请选择当前作品的章节、视角、会话和有效页码")
	}
	// 定位和取页期间不插入新轮次，避免命中落到相邻页。
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	db, err := a.Store.Project(project)
	if err != nil {
		return out, err
	}
	if focus != "" {
		var newer int
		err = db.QueryRow("SELECT count(*) FROM ai_runs"+where+" AND rowid>(SELECT rowid FROM ai_runs WHERE id=?5)",
			chapter, observer, project, thread, focus).Scan(&newer)
		if err != nil {
			return out, err
		}
		page = newer / size
	}
	items, err := a.readRunsLocked(db, where+" ORDER BY rowid DESC LIMIT ?5 OFFSET ?6", chapter, observer, project, thread, size+1, page*size)
	if err != nil {
		return out, err
	}
	if len(items) > size {
		out.More = true
		items = items[:size]
	}
	if focus != "" && !slices.ContainsFunc(items, func(r AIRun) bool { return r.ID == focus }) {
		return ThreadPage{}, errors.New("本会话中未找到该轮对话")
	}
	slices.Reverse(items)
	out.Items, out.Page = items, page
	return out, nil
}

type ChatInstruction struct {
	Task      string `json:"task"`
	Text      string `json:"text"`
	PlanCount int    `json:"planCount,omitempty"`
	Favorite  bool   `json:"favorite,omitempty"`
	Archived  bool   `json:"archived,omitempty"`
}

// 归档回复保留只读状态，仅允许取回备份时收藏过的指令。
const reusableRun = `(data->>'$.status'='completed' OR (data->>'$.status'='archived' AND data->>'$.importedFavorite'=1))`

func (a *AI) ReadChatInstruction(project, chapter, observer, id string) (ChatInstruction, error) {
	var q ChatInstruction
	if project != a.Store.ActiveProject() || chapter == "" || chapter == "*" || observer == "" || id == "" {
		return q, errors.New("请选择当前作品的章节、视角和对话轮次")
	}
	db, err := a.Store.Project(project)
	if err != nil {
		return q, err
	}
	err = db.QueryRow(`SELECT data->>'$.request.task',coalesce(data->>'$.request.text',''),
		coalesce(data->>'$.request.planCount',0),coalesce(data->>'$.favoriteAt',0)>0,
		data->>'$.status'='archived' FROM ai_runs`+chatWhere+`
		AND id=?4 AND data->>'$.id'=id AND `+reusableRun,
		chapter, observer, project, id).Scan(&q.Task, &q.Text, &q.PlanCount, &q.Favorite, &q.Archived)
	if err != nil && err != sql.ErrNoRows {
		return ChatInstruction{}, err
	}
	if models.AITasks[q.Task] == "" || !models.HasVisibleText(q.Text) || len(q.Text) > 64000 ||
		observer != "作者" && q.Task != "构思" && q.Task != "剧情推演" {
		return ChatInstruction{}, errors.New("当前视角下没有可复用的已完成指令")
	}
	return q, nil
}

func (a *AI) SetInstructionFavorite(project, chapter, observer, id string, favorite bool) error {
	q, err := a.ReadChatInstruction(project, chapter, observer, id)
	if err != nil || q.Favorite == favorite {
		return err
	}
	db, err := a.Store.Project(project)
	if err != nil {
		return err
	}
	var stamp int64
	if favorite {
		stamp = time.Now().UnixMilli()
	}
	result, err := db.Exec(`UPDATE ai_runs SET data=CASE WHEN ?5=0 THEN json_remove(data,'$.favoriteAt')
		ELSE json_set(data,'$.favoriteAt',?5) END`+chatWhere+`
		AND id=?4 AND data->>'$.id'=id AND `+reusableRun+`
		AND (SELECT status FROM project_meta)='在写'`, chapter, observer, project, id, stamp)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("作品或对话状态已变化，请重新打开指令")
	}
	return nil
}

type ChatHit struct {
	ID       string `json:"id"`
	Chapter  string `json:"chapter"`
	Thread   string `json:"thread"`
	Task     string `json:"task"`
	Stamp    string `json:"stamp"`
	Prompt   bool   `json:"prompt"`
	Excerpt  string `json:"excerpt"`
	Turns    int    `json:"turns,omitempty"`
	Reusable bool   `json:"reusable,omitempty"`
}

type ChatPage struct {
	Items []ChatHit `json:"items"`
	More  bool      `json:"more"`
}

func (a *AI) SearchChat(project, chapter, observer, query string, page int) (ChatPage, error) {
	query = strings.TrimSpace(query)
	if query == "" || strings.ContainsRune(query, 0) || utf8.RuneCountInString(query) > 64 {
		return ChatPage{}, errors.New("请输入 1 至 64 个字符的关键词")
	}
	return a.chatPage(project, chapter, observer, query, page, nil)
}

func (a *AI) ListChatThreads(project, chapter, observer string, page int) (ChatPage, error) {
	return a.chatPage(project, chapter, observer, "", page, nil)
}

func (a *AI) ListFavoriteInstructions(project, observer string, page int) (ChatPage, error) {
	return a.SearchFavoriteInstructions(project, observer, "", "", page)
}

func (a *AI) SearchFavoriteInstructions(project, observer, task, query string, page int) (ChatPage, error) {
	query = strings.TrimSpace(query)
	if strings.ContainsRune(query, 0) || utf8.RuneCountInString(query) > 64 {
		return ChatPage{}, errors.New("关键词最多 64 个字符，不能包含空字符")
	}
	if task != "" && (models.AITasks[task] == "" || observer != "作者" && task != "构思" && task != "剧情推演") {
		return ChatPage{}, errors.New("请选择当前视角可用的任务")
	}
	return a.chatPage(project, "*", observer, query, page, &task)
}

func (a *AI) chatPage(project, chapter, observer, query string, page int, favoriteTask *string) (ChatPage, error) {
	const size = 20
	out := ChatPage{Items: []ChatHit{}}
	if project != a.Store.ActiveProject() || chapter == "" || observer == "" || page < 0 || page > math.MaxInt/size {
		return out, errors.New("请选择当前作品的章节、视角和有效页码")
	}
	db, err := a.Store.Project(project)
	if err != nil {
		return out, err
	}
	const scope = " FROM ai_runs" + chatWhere
	args := []any{chapter, observer, project, size + 1, page * size}
	// 先按会话分页，再读取每个会话最后一轮的指令摘要。
	stmt := `WITH latest AS (
		SELECT max(rowid) AS n,count(*) AS turns` + scope + `
		GROUP BY chapter,thread ORDER BY n DESC LIMIT ?4 OFFSET ?5
	)
	SELECT id,chapter,thread,data->>'$.request.task',coalesce(data->>'$.stamp',''),1,
		substr(coalesce(data->>'$.request.text',''),1,40),turns,0
	FROM latest JOIN ai_runs ON ai_runs.rowid=n ORDER BY n DESC`
	if favoriteTask != nil {
		stmt = `WITH favorites AS (
			SELECT rowid AS n,id,chapter,thread,data->>'$.request.task' AS task,coalesce(data->>'$.stamp','') AS stamp,
			data->>'$.request.text' AS prompt,data->>'$.favoriteAt' AS saved` + scope + `
			AND data->>'$.favoriteAt'>0 AND ` + reusableRun + ` AND data->>'$.id'=id
		)
		SELECT id,chapter,thread,task,stamp,1,substr(prompt,max(1,instr(prompt,?6)-16),80),0,1
		FROM favorites WHERE (?7='' OR task=?7) AND instr(prompt,?6)>0
		ORDER BY saved DESC,n DESC LIMIT ?4 OFFSET ?5`
		args = append(args, query, *favoriteTask)
	} else if query != "" {
		// 每轮只列一次，指令优先。仅检索对话中可见的两段文字。
		stmt = `WITH turns AS (
			SELECT rowid AS n,id,chapter,thread,data->>'$.request.task' AS task,coalesce(data->>'$.stamp','') AS stamp,
			coalesce(data->>'$.request.text','') AS prompt,data->>'$.text' AS reply,
			` + reusableRun + ` AS can_reuse` + scope + `
		), hits AS (
			SELECT *,instr(prompt,?6) AS p,instr(reply,?6) AS r FROM turns
		)
		SELECT id,chapter,thread,task,stamp,p>0,substr(CASE WHEN p>0 THEN prompt ELSE reply END,
			max(1,(CASE WHEN p>0 THEN p ELSE r END)-16),length(?6)+40),0,coalesce(can_reuse,0) AND trim(prompt)<>''
		FROM hits WHERE p>0 OR r>0 ORDER BY n DESC LIMIT ?4 OFFSET ?5`
		args = append(args, query)
	}
	rows, err := db.Query(stmt, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.Items) == size {
			out.More = true
			break
		}
		var hit ChatHit
		if err = rows.Scan(&hit.ID, &hit.Chapter, &hit.Thread, &hit.Task, &hit.Stamp, &hit.Prompt, &hit.Excerpt, &hit.Turns, &hit.Reusable); err != nil {
			return out, err
		}
		out.Items = append(out.Items, hit)
	}
	return out, rows.Err()
}

func (a *AI) ListCandidates(project, chapter string) ([]AIRun, error) {
	runs, err := a.runs(project, "WHERE chapter=? AND json_extract(data,'$.status')='completed' ORDER BY rowid DESC", chapter)
	return slices.DeleteFunc(runs, func(r AIRun) bool { return r.Status != "completed" }), err
}
