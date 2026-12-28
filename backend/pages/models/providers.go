package models

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"heartpen-ai/internal/store"
)

type Models struct {
	Store *store.State
	Jobs  modelState
}

type modelState struct {
	sync.Mutex
	once     sync.Once
	err      error
	Previews map[string]AIPreview
	Active   map[string]context.CancelFunc
	WG       sync.WaitGroup
}

func InitModels(a *Models) error {
	m := &a.Jobs
	m.once.Do(func() {
		m.Active = make(map[string]context.CancelFunc)
		m.Previews = make(map[string]AIPreview)
		_, m.err = a.Store.DB.Exec(`UPDATE model_usage SET status='待核对' WHERE status='预留'`)
	})
	return m.err
}

func StopModels(a *Models) {
	a.Jobs.Lock()
	for _, cancel := range a.Jobs.Active {
		cancel()
	}
	clear(a.Jobs.Previews)
	a.Jobs.Unlock()
	a.Jobs.WG.Wait()
}

func (a *Models) ListProviders() ([]Provider, error) {
	if e := InitModels(a); e != nil {
		return nil, e
	}
	rows, e := a.Store.DB.Query("SELECT config FROM model_provider ORDER BY rowid")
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

func LookupProvider(a *Models, id string) (p Provider, e error) {
	var config string
	if e = InitModels(a); e != nil {
		return
	}
	if e = a.Store.DB.QueryRow("SELECT config FROM model_provider WHERE id=?", id).Scan(&config); e != nil {
		return
	}
	if e = json.Unmarshal([]byte(config), &p); e == nil {
		e = p.Valid()
	}
	return
}

func (a *Models) storeProvider(p Provider) error {
	config, e := json.Marshal(p)
	if e != nil {
		return e
	}
	_, e = a.Store.DB.Exec("INSERT INTO model_provider VALUES(?,?) ON CONFLICT(id) DO UPDATE SET config=excluded.config", p.ID, string(config))
	if e == nil {
		clear(a.Jobs.Previews)
	}
	return e
}

func (a *Models) SaveProvider(p Provider, key string) (Provider, error) {
	a.Jobs.Lock()
	defer a.Jobs.Unlock()
	if e := InitModels(a); e != nil {
		return Provider{}, e
	}
	p.URL = strings.TrimRight(strings.TrimSpace(p.URL), "/")
	p.Model = strings.TrimSpace(p.Model)
	if p.Name == "" {
		p.Name = p.Model
	}
	if e := p.Valid(); e != nil {
		return Provider{}, e
	}
	if p.Channel == "codex" {
		if e := VerifyCodex(p.CLI); e != nil {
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
		p.ID = store.NewID()
	} else {
		var e error
		prev, e = LookupProvider(a, p.ID)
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
		if e := WriteModelSecret(p, key); e != nil {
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
		DeleteModelSecret(prev)
	}
	return p, nil
}

func (a *Models) DisableProvider(id string, disabled bool) error {
	a.Jobs.Lock()
	defer a.Jobs.Unlock()
	p, e := LookupProvider(a, id)
	if e != nil {
		return e
	}
	p.Enabled = !disabled
	return a.storeProvider(p)
}

func AIKey(a *Models, p Provider) (string, error) {
	if !p.Enabled || a.Store.Offline() && p.Channel != "local" {
		return "", errors.New("通道已禁用或处于纯离线模式")
	}
	if p.Channel == "codex" {
		if e := VerifyCodex(p.CLI); e != nil {
			return "", e
		}
		if !p.HasKey {
			return "", errors.New("请先配置独立 API 密钥")
		}
	}
	if p.HasKey {
		return ReadModelSecret(p)
	}
	return "", nil
}

func ModelContext(a *Models, id string, d time.Duration) (context.Context, context.CancelFunc) {
	ctx := a.Store.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	a.Jobs.Active[id] = cancel
	a.Jobs.WG.Add(1)
	return ctx, func() { cancel(); a.Jobs.Lock(); delete(a.Jobs.Active, id); a.Jobs.Unlock(); a.Jobs.WG.Done() }
}

func (a *Models) TestProvider(id string) error {
	return a.testProvider(id, false)
}

func (a *Models) TestStructuredOutput(id string) error {
	return a.testProvider(id, true)
}

func (a *Models) testProvider(id string, structured bool) error {
	a.Jobs.Lock()
	p, e := LookupProvider(a, id)
	if e != nil {
		a.Jobs.Unlock()
		return e
	}
	key, e := AIKey(a, p)
	if e != nil {
		a.Jobs.Unlock()
		return e
	}
	run := store.NewID()
	task, prompt, input := "连接测试", "请只回复 OK", 64
	if structured {
		if p.Channel == "codex" {
			a.Jobs.Unlock()
			return errors.New("当前 Codex CLI 通道仅检测文本生成")
		}
		task, prompt, input = "结构化测试", "请只返回 JSON 对象，字段 ok 为布尔值 true。", 512
		p.probeSchema = true
	}
	if e = Reserve(a, run, "", task, p, input, 32); e != nil {
		a.Jobs.Unlock()
		return e
	}
	ctx, done := ModelContext(a, run, 30*time.Second)
	defer done()
	a.Jobs.Unlock()
	allowed := func() bool {
		latest, err := LookupProvider(a, id)
		return err == nil && latest.Enabled && latest.Model == p.Model && latest.URL == p.URL && !a.Store.Offline()
	}
	start := time.Now()
	var reply strings.Builder
	in, out, err := StreamModel(ctx, p, key, prompt, 32, allowed, func(chunk string) error { reply.WriteString(chunk); return ctx.Err() })
	if err == nil && structured {
		var result map[string]bool
		if json.Unmarshal([]byte(reply.String()), &result) != nil || len(result) != 1 || !result["ok"] {
			err = errors.New("模型返回内容不符合指定 JSON 结构")
		}
	}
	elapsed := time.Since(start).Milliseconds()
	if e = Settle(a, run, p, in, out); e != nil {
		return e
	}
	a.Jobs.Lock()
	defer a.Jobs.Unlock()
	latest, e := LookupProvider(a, id)
	if e != nil {
		return e
	}
	if !latest.Enabled || latest.Model != p.Model || latest.URL != p.URL {
		return errors.New("配置已变更，请重新测试")
	}
	if structured {
		latest.Structured, latest.StructuredTime = err == nil, store.NowText()
	} else {
		latest.Tested = err == nil
		latest.UsageVerified = err == nil && in > 0 && out > 0
		latest.TestMillis, latest.TestTime = elapsed, store.NowText()
	}
	if e = a.storeProvider(latest); e != nil {
		return e
	}
	return err
}
