package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"heartpen-ai/pages/models"
)

// 仅在作者点选后，把已复核的预览送到内置回环预设，禁用代理和重定向。
func (a *AI) CountLocalInput(id, token string) (int, error) {
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	v, ok := a.Models.Jobs.Previews[id]
	if !ok || token != v.Token || time.Now().After(v.Expires) {
		return 0, errors.New("预览已过期")
	}
	p, e := models.LookupProvider(a.Models, v.Request.ProviderID)
	const base = "http://127.0.0.1:18521"
	if e != nil || !p.Enabled || p.Channel != "local" || p.URL != base+"/v1" || p.Model != "heartpen-qwen" || p.HasKey {
		return 0, errors.New("仅支持无密钥的本地千问预设")
	}
	prompt, e := Prompt(a, v.Request, p)
	if e != nil || prompt != v.Prompt {
		return 0, errors.New("预览内容或授权已变化")
	}
	ctx, cancel := context.WithTimeout(a.Store.Ctx, 3*time.Second)
	defer cancel()
	transport := http.Transport{DisableKeepAlives: true}
	post := func(path string, body, result any) error {
		data, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, "POST", base+path, bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := transport.RoundTrip(req)
		if err != nil {
			return errors.New("本地千问未启动或超时")
		}
		defer res.Body.Close()
		if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(result) != nil {
			return errors.New("本地引擎未提供分词结果")
		}
		return nil
	}
	var tpl struct{ Prompt string }
	var count struct{ Tokens []int }
	if e = post("/apply-template", map[string]any{"messages": []map[string]string{{"role": "user", "content": prompt}}}, &tpl); e != nil {
		return 0, e
	}
	if tpl.Prompt == "" {
		return 0, errors.New("本地模型缺少对话模板")
	}
	if e = post("/tokenize", map[string]any{"content": tpl.Prompt, "parse_special": true, "add_special": true}, &count); e != nil {
		return 0, e
	}
	if len(count.Tokens) == 0 {
		return 0, errors.New("没有可计数的词元")
	}
	return len(count.Tokens), nil
}
