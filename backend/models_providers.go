package main

import (
	"context"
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
