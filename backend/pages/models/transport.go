package models

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"heartpen-ai/internal/store"
)

// 只判断是否含正文，保留有效文字和表情中的连接符、变体选择符。
func HasVisibleText(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return true
		}
	}
	return false
}

type Provider struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Channel        string   `json:"channel"`
	URL            string   `json:"url"`
	Model          string   `json:"model"`
	Currency       string   `json:"currency"`
	Input          *float64 `json:"input"`
	Output         *float64 `json:"output"`
	Enabled        bool     `json:"enabled"`
	HasKey         bool     `json:"hasKey"`
	Tested         bool     `json:"tested"`
	CLI            string   `json:"cli,omitempty"`
	Window         int      `json:"window"`
	UsageVerified  bool     `json:"usageVerified"`
	Structured     bool     `json:"structured"`
	StructuredTime string   `json:"structuredTime"`
	probeSchema    bool
	OutlineCount   int    `json:"-"`
	TestMillis     int64  `json:"testMillis"`
	TestTime       string `json:"testTime"`
}

func (p Provider) Valid() error {
	if p.Window != 0 && (p.Window < 1024 || p.Window > 2000000) {
		return errors.New("上下文窗口应为 1024 至 2000000 个词元")
	}
	u, err := url.Parse(p.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(p.URL, "?#") || len(p.URL) > 1024 || strings.TrimSpace(p.Model) == "" || len(p.Model) > 200 || len(p.Name) > 128 || (p.Currency != "CNY" && p.Currency != "USD") {
		return errors.New("INVALID_INPUT 请检查地址、模型和币种")
	}
	if p.Channel == "codex" {
		if p.URL != "https://api.openai.com/v1" || !codexModel.MatchString(p.Model) || p.CLI == "" {
			return errors.New("请选择已核验的 codex.exe 并填写有效模型名")
		}
	} else if p.Channel == "local" {
		if !net.ParseIP(u.Hostname()).IsLoopback() || (u.Scheme != "http" && u.Scheme != "https") {
			return errors.New("本地模型仅允许回环地址，如 http://127.0.0.1:11434/v1")
		}
	} else if u.Scheme != "https" || !(p.Channel == "compat" || p.Channel == "openai" && p.URL == "https://api.openai.com/v1" || p.Channel == "claude" && p.URL == "https://api.anthropic.com/v1") {
		return errors.New("只允许官方接口或 HTTPS 兼容服务")
	}
	for _, price := range []*float64{p.Input, p.Output} {
		if price != nil && (*price < 0 || *price > 1e7 || math.IsNaN(*price)) {
			return errors.New("单价无效")
		}
	}
	return nil
}

var ErrTruncated = errors.New("达到模型输出上限，内容已截断，仅供查看。请缩短任务或提高输出上限后重新生成")

type modelFrame struct {
	Type    string
	Error   json.RawMessage
	Choices []struct {
		Delta        struct{ Content string }
		FinishReason string `json:"finish_reason"`
	}
	Delta struct {
		Text       string
		StopReason string `json:"stop_reason"`
	}
	Message struct {
		Usage struct {
			Input int `json:"input_tokens"`
		}
	}
	Usage struct {
		Prompt     int `json:"prompt_tokens"`
		Completion int `json:"completion_tokens"`
		Output     int `json:"output_tokens"`
	}
}

func (p Provider) authorize(req *http.Request, key string) {
	if p.Channel == "claude" {
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("x-api-key", key)
	} else if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

func (a *Models) ListProviderModels(id string) ([]string, error) {
	a.Jobs.Lock()
	p, err := LookupProvider(a, id)
	if err != nil {
		a.Jobs.Unlock()
		return nil, err
	}
	if p.Channel == "codex" {
		a.Jobs.Unlock()
		return nil, errors.New("Codex CLI 请手动填写模型")
	}
	key, err := AIKey(a, p)
	if err != nil {
		a.Jobs.Unlock()
		return nil, err
	}
	ctx, done := ModelContext(a, store.NewID(), 12*time.Second)
	a.Jobs.Unlock()
	defer done()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL+"/models", nil)
	if err != nil {
		return nil, errors.New("模型列表地址无效")
	}
	p.authorize(req, key)
	resp, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(req)
	if err != nil {
		return nil, errors.New("无法连接模型目录，请检查地址或稍后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("模型目录返回 HTTP %d，请核对权限或手动填写模型", resp.StatusCode)
	}
	var reply struct{ Data []struct{ ID string } }
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &reply) != nil {
		return nil, errors.New("模型列表响应无效或过大")
	}
	var names []string
	seen := map[string]bool{}
	for _, item := range reply.Data {
		name := strings.TrimSpace(item.ID)
		if name != "" && len(name) <= 200 && !seen[name] && !strings.ContainsAny(name, "\r\n\x00") {
			names = append(names, name)
			seen[name] = true
		}
	}
	if len(names) == 0 {
		return nil, errors.New("服务未列出可用模型，请手动填写")
	}
	return names, nil
}

func StreamModel(ctx context.Context, p Provider, key, prompt string, limit int, allowed func() bool, emit func(string) error) (input, output int, err error) {
	if p.Channel == "codex" {
		if err := p.Valid(); err != nil {
			return 0, 0, err
		}
		return RunCodex(ctx, p, key, prompt, limit, allowed, emit)
	}
	path := "/chat/completions"
	body := map[string]any{"model": p.Model, "stream": true, "messages": []map[string]string{{"role": "user", "content": prompt}}}
	switch p.Channel {
	case "claude":
		path = "/messages"
		body["max_tokens"] = limit
	case "openai":
		body["max_completion_tokens"] = limit
		body["stream_options"] = map[string]bool{"include_usage": true}
	default:
		body["max_tokens"] = limit
		// ponytail: 仅对已验证的千问预设索取用量，其他服务确认支持后再启用。
		if p.Channel == "local" && p.Model == "heartpen-qwen" {
			body["stream_options"] = map[string]bool{"include_usage": true}
			if p.OutlineCount > 0 {
				body["response_format"] = json.RawMessage(fmt.Sprintf(`{"type":"json_schema","json_schema":{"name":"outline","strict":true,"schema":{
					"type":"object","properties":{"总纲":{"type":"string","minLength":1},"章节":{"type":"array","minItems":%d,"maxItems":%d,
					"items":{"type":"object","properties":{"章名":{"type":"string","minLength":1},"章纲":{"type":"string","minLength":1}},
					"required":["章名","章纲"],"additionalProperties":false}}},"required":["总纲","章节"],"additionalProperties":false}}}`, p.OutlineCount, p.OutlineCount))
			}
		}
	}
	if p.probeSchema {
		schema := json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)
		if p.Channel == "claude" {
			body["output_config"] = map[string]any{"format": map[string]any{"type": "json_schema", "schema": schema}}
		} else {
			body["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "check", "strict": true, "schema": schema}}
		}
	}
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", p.URL+path, bytes.NewReader(data))
	if err != nil {
		return 0, 0, errors.New("模型地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	p.authorize(req, key)
	// 禁止重定向、环境代理和自动重发计费请求。
	req.GetBody = nil
	transport := &http.Transport{DisableKeepAlives: true}
	res, err := transport.RoundTrip(req)
	if err != nil {
		return 0, 0, errors.New("PROVIDER_UNAVAILABLE 连接失败或超时，计费待核对，重发可能重复收费")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return 0, 0, fmt.Errorf("PROVIDER_UNAVAILABLE HTTP %d，请核对地址、授权与模型", res.StatusCode)
	}
	scan := bufio.NewScanner(io.LimitReader(res.Body, 8<<20))
	scan.Buffer(make([]byte, 4096), 1<<20)
	sent := 0
	hasText := false
	// 终止原因可能先于用量回执，读到流结束再判断能否采纳。
	var stopErr error
	for scan.Scan() {
		line := scan.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		raw := strings.TrimSpace(line[5:])
		var f modelFrame
		if raw != "[DONE]" && (json.Unmarshal([]byte(raw), &f) != nil || (len(f.Error) > 0 && string(f.Error) != "null") || f.Type == "error") {
			return input, output, errors.New("厂商响应异常，已停止接收")
		}
		if raw == "[DONE]" || f.Type == "message_stop" {
			if stopErr != nil {
				return input, output, stopErr
			}
			if !hasText {
				return input, output, errors.New("模型没有返回有效文本，原稿未改动")
			}
			return input, output, nil
		}
		var chunk, reason string
		if p.Channel == "claude" {
			chunk = f.Delta.Text
			reason = f.Delta.StopReason
			if f.Type == "message_start" {
				input = f.Message.Usage.Input
			}
			if f.Type == "message_delta" {
				output = f.Usage.Output
			}
		} else {
			if len(f.Choices) > 0 {
				chunk = f.Choices[0].Delta.Content
				reason = f.Choices[0].FinishReason
			}
			if f.Usage.Prompt > 0 {
				input, output = f.Usage.Prompt, f.Usage.Completion
			}
		}
		switch reason {
		case "", "stop", "end_turn", "stop_sequence":
		case "length", "max_tokens", "model_context_window_exceeded":
			stopErr = ErrTruncated
		default:
			stopErr = errors.New("模型未正常完成，结果仅供查看")
		}
		if chunk != "" {
			hasText = hasText || HasVisibleText(chunk)
			sent += len(chunk)
			if sent > 1<<20 {
				return input, output, errors.New("模型返回内容超限")
			}
			if err = emit(chunk); err != nil {
				return input, output, err
			}
		}
	}
	return input, output, errors.New("响应中断或不支持流式输出，重发可能重复收费")
}
