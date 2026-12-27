package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

type modelState struct {
	sync.Mutex
	once     sync.Once
	err      error
	previews map[string]AIPreview
	active   map[string]context.CancelFunc
	wg       sync.WaitGroup
}

func (a *App) initModels() error {
	m := &a.models
	m.once.Do(func() {
		m.active = make(map[string]context.CancelFunc)
		m.previews = make(map[string]AIPreview)
		_, m.err = a.db.Exec(`UPDATE model_usage SET status='待核对' WHERE status='预留'`)
	})
	return m.err
}

const modelSchema = `CREATE TABLE IF NOT EXISTS model_provider(id TEXT PRIMARY KEY, config TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS model_task(task TEXT PRIMARY KEY, provider TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS model_budget(currency TEXT PRIMARY KEY, amount REAL, hard INTEGER);
 CREATE TABLE IF NOT EXISTS model_usage(id TEXT PRIMARY KEY, project TEXT, stamp TEXT, provider TEXT, task TEXT, currency TEXT, status TEXT, cost REAL, input INTEGER, output INTEGER);
 CREATE TABLE IF NOT EXISTS model_payments(id TEXT PRIMARY KEY REFERENCES model_usage(id),paid REAL NOT NULL CHECK(paid BETWEEN 0 AND 1e9),checked TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS model_ops(op TEXT PRIMARY KEY,preview TEXT,run TEXT);`

func (a *App) stopModels() {
	a.models.Lock()
	for _, cancel := range a.models.active {
		cancel()
	}
	clear(a.models.previews)
	a.models.Unlock()
	a.models.wg.Wait()
}

func (a *App) ListProviders() ([]Provider, error) {
	if e := a.initModels(); e != nil {
		return nil, e
	}
	rows, e := a.db.Query("SELECT config FROM model_provider ORDER BY rowid")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []Provider{}
	for rows.Next() {
		var config string
		var p Provider
		if e = rows.Scan(&config); e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(config), &p); e != nil {
			return nil, e
		}
		list = append(list, p)
	}
	return list, rows.Err()
}
func (a *App) provider(id string) (p Provider, e error) {
	var config string
	if e = a.initModels(); e != nil {
		return
	}
	if e = a.db.QueryRow("SELECT config FROM model_provider WHERE id=?", id).Scan(&config); e != nil {
		return
	}
	if e = json.Unmarshal([]byte(config), &p); e == nil {
		e = p.valid()
	}
	return
}
func (a *App) storeProvider(p Provider) error {
	config, e := json.Marshal(p)
	if e != nil {
		return e
	}
	_, e = a.db.Exec("INSERT INTO model_provider VALUES(?,?) ON CONFLICT(id) DO UPDATE SET config=excluded.config", p.ID, string(config))
	if e == nil {
		clear(a.models.previews)
	}
	return e
}
func (a *App) SaveProvider(p Provider, key string) (Provider, error) {
	a.models.Lock()
	defer a.models.Unlock()
	if e := a.initModels(); e != nil {
		return Provider{}, e
	}
	p.URL = strings.TrimRight(strings.TrimSpace(p.URL), "/")
	p.Model = strings.TrimSpace(p.Model)
	if p.Name == "" {
		p.Name = p.Model
	}
	if e := p.valid(); e != nil {
		return Provider{}, e
	}
	if p.Channel == "codex" {
		if e := verifyCodex(p.CLI); e != nil {
			return Provider{}, e
		}
	} else {
		p.CLI = ""
	}
	p.HasKey = false
	p.Tested = false
	p.Structured, p.StructuredTime = false, ""
	p.UsageVerified, p.TestMillis, p.TestTime = false, 0, ""
	var prev Provider
	if p.ID == "" {
		p.ID = newID()
	} else {
		var e error
		prev, e = a.provider(p.ID)
		if e != nil {
			return Provider{}, e
		}
		if prev.Channel != p.Channel {
			return Provider{}, errors.New("更换通道请另建连接")
		}
		if prev.URL == p.URL {
			p.HasKey = prev.HasKey
		}
	}
	key = strings.TrimSpace(key)
	if key != "" {
		if len(key) > 2500 || strings.ContainsAny(key, "\r\n\x00") {
			return Provider{}, errors.New("凭据无效")
		}
		if e := writeModelSecret(p, key); e != nil {
			return Provider{}, e
		}
		p.HasKey = true
	} else if !p.HasKey && (p.Channel == "openai" || p.Channel == "claude" || p.Channel == "codex") {
		return Provider{}, errors.New("请填写 API 密钥")
	}
	if e := a.storeProvider(p); e != nil {
		return Provider{}, e
	}
	if prev.HasKey && p.URL != prev.URL {
		deleteModelSecret(prev)
	}
	return p, nil
}

func (a *App) DisableProvider(id string, disabled bool) error {
	a.models.Lock()
	defer a.models.Unlock()
	p, e := a.provider(id)
	if e != nil {
		return e
	}
	p.Enabled = !disabled
	return a.storeProvider(p)
}

var aiTasks = map[string]string{
	"前情摘要":  "仅依据本章正文提炼关键事件、转折、人物状态和未解伏笔。使用中文，保留不确定性，不补写情节，不输出分析过程。",
	"一致性检查": "逐项核对人物动机、认知、天气、技能条件与跨地点行程。每条给出原文短引、段号、冲突依据和建议。区分明确矛盾与待核实推测，证据不足时不要下结论。",
	"构思":    "回答作者的问题，所有建议均待确认。",
	"续写":    "只返回新增正文，每段一行，不重复已有段落。",
	"改写":    "仅改写选区，保持原段数与顺序，每段一行，只返回正文。",
	"润色":    "仅润色选区，保留事实、段数与顺序，每段一行，只返回正文。",
	"剧情推演":  "提出三个不同分支，每个分支说明代价和后果，每个分支一行。",
}

func (a *App) SetTaskModel(task, id string) error {
	a.models.Lock()
	defer a.models.Unlock()
	if e := a.initModels(); e != nil {
		return e
	}
	if aiTasks[task] == "" {
		return errors.New("任务无效")
	}
	if id != "" {
		if p, e := a.provider(id); e != nil || !p.Enabled {
			return errors.New("通道不可用")
		}
	}
	_, e := a.db.Exec("INSERT OR REPLACE INTO model_task VALUES(?,?)", task, id)
	clear(a.models.previews)
	return e
}
func (a *App) TaskModels() (map[string]string, error) {
	if e := a.initModels(); e != nil {
		return nil, e
	}
	rows, e := a.db.Query("SELECT task,provider FROM model_task")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := map[string]string{}
	for rows.Next() {
		var task, id string
		if e = rows.Scan(&task, &id); e != nil {
			return nil, e
		}
		result[task] = id
	}
	return result, rows.Err()
}

type AIBudget struct {
	Amount float64 `json:"amount"`
	Hard   bool    `json:"hard"`
}
type AIUsage struct {
	ID       string   `json:"id"`
	Project  string   `json:"project"`
	Stamp    string   `json:"stamp"`
	Provider string   `json:"provider"`
	Task     string   `json:"task"`
	Currency string   `json:"currency"`
	Status   string   `json:"status"`
	Cost     *float64 `json:"cost"`
	Paid     *float64 `json:"paid"`
	Checked  string   `json:"checked"`
	Input    int      `json:"input"`
	Output   int      `json:"output"`
}
type AIAccount struct {
	Budgets map[string]AIBudget `json:"budgets"`
	Rows    []AIUsage           `json:"rows"`
}

func (a *App) SetBudget(currency string, amount float64, hard bool) error {
	a.models.Lock()
	defer a.models.Unlock()
	if e := a.initModels(); e != nil {
		return e
	}
	if (currency != "CNY" && currency != "USD") || !(amount >= 0 && amount <= 1e9) {
		return errors.New("预算无效")
	}
	_, e := a.db.Exec("INSERT OR REPLACE INTO model_budget VALUES(?,?,?)", currency, amount, hard)
	return e
}

// 保留原始回执和估价，人工核对只能追加一次，与预算预留共用同一把锁。
func (a *App) ReconcileUsage(id, currency string, amount float64) error {
	if id == "" || len(id) > 128 || (currency != "CNY" && currency != "USD") || !(amount >= 0 && amount <= 1e9) {
		return errors.New("请检查请求编号、币种和实付金额")
	}
	a.models.Lock()
	defer a.models.Unlock()
	if e := a.initModels(); e != nil {
		return e
	}
	r, e := a.db.Exec(`INSERT INTO model_payments(id,paid,checked) SELECT id,?,? FROM model_usage
 WHERE id=? AND currency=? AND status IN ('待核对','已回执') ON CONFLICT(id) DO NOTHING`, amount, nowText(), id, currency)
	if e != nil {
		return e
	}
	if n, e := r.RowsAffected(); e != nil {
		return e
	} else if n != 1 {
		return errors.New("账目不匹配、仍在预留或已核对，请刷新后检查")
	}
	return nil
}
func (a *App) QueryUsage() (v AIAccount, e error) {
	if e = a.initModels(); e != nil {
		return
	}
	v.Budgets = map[string]AIBudget{}
	v.Rows = []AIUsage{}
	for _, cur := range []string{"CNY", "USD"} {
		var b AIBudget
		e = a.db.QueryRow("SELECT amount,hard FROM model_budget WHERE currency=?", cur).Scan(&b.Amount, &b.Hard)
		if e != nil && e != sql.ErrNoRows {
			return
		}
		v.Budgets[cur] = b
	}
	rows, e := a.db.Query("SELECT u.*,paid,coalesce(checked,'') FROM model_usage u LEFT JOIN model_payments USING(id) WHERE stamp>=? ORDER BY u.rowid DESC", time.Now().Format("2006-01"))
	if e != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u AIUsage
		if e = rows.Scan(&u.ID, &u.Project, &u.Stamp, &u.Provider, &u.Task, &u.Currency, &u.Status, &u.Cost, &u.Input, &u.Output, &u.Paid, &u.Checked); e != nil {
			return
		}
		v.Rows = append(v.Rows, u)
	}
	return v, rows.Err()
}
func (p Provider) price(in, out int) *float64 {
	if p.Input == nil || p.Output == nil {
		return nil
	}
	cost := (float64(in)**p.Input + float64(out)**p.Output) / 1e6
	return &cost
}

// 预留时持有模型锁。回执不明时保留预留额。
func (a *App) reserve(id, project, task string, p Provider, in, out int) error {
	var cap float64
	now := time.Now()
	e := a.db.QueryRow(`SELECT amount FROM model_budget WHERE currency=? AND hard=1`, p.Currency).Scan(&cap)
	cost := p.price(in, out)
	if p.Channel == "codex" {
		if out < 16 {
			return errors.New("Codex 输出上限至少 16 tokens")
		}
		if e == nil {
			return errors.New("BUDGET_LIMIT 硬预算下禁止调用 Codex CLI")
		}
	}
	if e == nil {
		var used float64
		var unknown int
		e = a.db.QueryRow(`SELECT total(coalesce(paid,cost)),count(*)-count(coalesce(paid,cost))
 FROM model_usage LEFT JOIN model_payments USING(id) WHERE stamp>=? AND currency=?`, now.Format("2006-01"), p.Currency).Scan(&used, &unknown)
		if e != nil {
			return e
		}
		if cost == nil || unknown > 0 || used+*cost > cap {
			return errors.New("BUDGET_LIMIT 费用未知或超过本月硬预算")
		}
	} else if e != sql.ErrNoRows {
		return e
	}
	_, e = a.db.Exec(`INSERT INTO model_usage VALUES(?,?,?,?,?,?,'预留',?,?,?)`, id, project, now.Format("2006-01-02 15:04:05"), p.Name+" · "+p.Model, task, p.Currency, cost, in, out)
	return e
}
func (a *App) settle(id string, p Provider, in, out int) error {
	if in <= 0 || out <= 0 || in > 1e9 || out > 1e9 {
		_, e := a.db.Exec("UPDATE model_usage SET status='待核对' WHERE id=?", id)
		return e
	}
	_, e := a.db.Exec("UPDATE model_usage SET status='已回执',cost=?,input=?,output=? WHERE id=?", p.price(in, out), in, out, id)
	return e
}
func (a *App) aiKey(p Provider) (string, error) {
	if !p.Enabled || a.offline() && p.Channel != "local" {
		return "", errors.New("通道已禁用或处于纯离线模式")
	}
	if p.Channel == "codex" {
		if e := verifyCodex(p.CLI); e != nil {
			return "", e
		}
		if !p.HasKey {
			return "", errors.New("请先配置独立 API 密钥")
		}
	}
	if p.HasKey {
		return readModelSecret(p)
	}
	return "", nil
}
func (a *App) modelContext(id string, d time.Duration) (context.Context, context.CancelFunc) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	a.models.active[id] = cancel
	a.models.wg.Add(1)
	return ctx, func() { cancel(); a.models.Lock(); delete(a.models.active, id); a.models.Unlock(); a.models.wg.Done() }
}
func (a *App) TestProvider(id string) error {
	return a.testProvider(id, false)
}
func (a *App) TestStructuredOutput(id string) error {
	return a.testProvider(id, true)
}
func (a *App) testProvider(id string, structured bool) error {
	a.models.Lock()
	p, e := a.provider(id)
	if e != nil {
		a.models.Unlock()
		return e
	}
	key, e := a.aiKey(p)
	if e != nil {
		a.models.Unlock()
		return e
	}
	run := newID()
	task, prompt, input := "连接测试", "请只回复 OK", 64
	if structured {
		if p.Channel == "codex" {
			a.models.Unlock()
			return errors.New("当前 Codex CLI 通道仅检测文本生成")
		}
		task, prompt, input = "结构化测试", "请只返回 JSON 对象，字段 ok 为布尔值 true。", 512
		p.probeSchema = true
	}
	if e = a.reserve(run, "", task, p, input, 32); e != nil {
		a.models.Unlock()
		return e
	}
	ctx, done := a.modelContext(run, 30*time.Second)
	defer done()
	a.models.Unlock()
	allowed := func() bool {
		latest, err := a.provider(id)
		return err == nil && latest.Enabled && latest.Model == p.Model && latest.URL == p.URL && !a.offline()
	}
	start := time.Now()
	var reply strings.Builder
	in, out, err := streamModel(ctx, p, key, prompt, 32, allowed, func(chunk string) error { reply.WriteString(chunk); return ctx.Err() })
	if err == nil && structured {
		var result map[string]bool
		if json.Unmarshal([]byte(reply.String()), &result) != nil || len(result) != 1 || !result["ok"] {
			err = errors.New("模型返回内容不符合指定 JSON 结构")
		}
	}
	elapsed := time.Since(start).Milliseconds()
	if e = a.settle(run, p, in, out); e != nil {
		return e
	}
	a.models.Lock()
	defer a.models.Unlock()
	latest, e := a.provider(id)
	if e != nil {
		return e
	}
	if !latest.Enabled || latest.Model != p.Model || latest.URL != p.URL {
		return errors.New("配置已变更，请重新测试")
	}
	if structured {
		latest.Structured, latest.StructuredTime = err == nil, nowText()
	} else {
		latest.Tested = err == nil
		latest.UsageVerified = err == nil && in > 0 && out > 0
		latest.TestMillis, latest.TestTime = elapsed, nowText()
	}
	if e = a.storeProvider(latest); e != nil {
		return e
	}
	return err
}
