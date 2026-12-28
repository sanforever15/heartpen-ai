package models

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
	"heartpen-ai/internal/store"
)

// 仅允许已核验 OpenAI 签名、工具开关与参数的 Windows x64 发行包。
const codexDigest = "2692c8c7bb2cf8b0aefe638741fc90236f4b824c59578ce84994f9de58200993"

var codexModel = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$")

var badCodex = errors.New("无法验证 Codex 只读隔离。请选用官方 Windows x64 0.163.0 或 0.180.0-alpha.5.1 的 codex.exe，不支持脚本或其他版本")

func VerifyCodex(path string) error {
	return checkCodex(path, io.Discard)
}

func checkCodex(path string, dst io.Writer) error {
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 || !strings.EqualFold(filepath.Base(path), "codex.exe") {
		return badCodex
	}
	f, e := os.Open(path)
	if e != nil {
		return badCodex
	}
	defer f.Close()
	// WindowsApps 的上级目录可能不可枚举，直接核验已打开的文件句柄。
	buf := make([]uint16, 32768)
	size, err := windows.GetFinalPathNameByHandle(windows.Handle(f.Fd()), &buf[0], uint32(len(buf)), 0)
	if err != nil || size >= uint32(len(buf)) || !strings.EqualFold(windows.UTF16ToString(buf[:size]), `\\?\`+path) {
		return badCodex
	}
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(hash, dst), io.LimitReader(f, 412363569))
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	if e != nil || !(n == 341270320 && digest == codexDigest || n == 412363568 && digest == "354298e06c4272b6e5413bfd0554bc8f35e7862bc0dabe432909948964751beb") {
		return badCodex
	}
	return nil
}

func (a *Models) PickCodex() (string, error) {
	path, e := runtime.OpenFileDialog(a.Store.Ctx, runtime.OpenDialogOptions{Title: "选择官方 Codex CLI 程序", Filters: []runtime.FileFilter{{DisplayName: "Codex CLI", Pattern: "codex.exe"}}})
	if e != nil || path == "" {
		return "", e
	}
	if e = VerifyCodex(path); e != nil {
		return "", e
	}
	return path, nil
}

// CLI 即使禁用所有扩展，仍会附加交互工具和工作目录信息。
// 仅接受一个本机请求，按确认的预览重建请求，真实密钥不进入子进程。
func CodexGateway(ctx context.Context, p Provider, key, prompt, token string, limit int, allowed func() bool) http.Handler {
	var used atomic.Bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer "+token || !used.CompareAndSwap(false, true) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		data, _ := json.Marshal(map[string]any{"model": p.Model, "input": prompt, "max_output_tokens": limit, "tool_choice": "none", "tools": []string{}, "store": false, "stream": true})
		req, e := http.NewRequestWithContext(ctx, "POST", p.URL+"/responses", bytes.NewReader(data))
		if e != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		req.GetBody = nil
		tr := http.Transport{DisableKeepAlives: true}
		if ctx.Err() != nil || !allowed() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		res, e := tr.RoundTrip(req)
		if e != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		scan := bufio.NewScanner(io.LimitReader(res.Body, 8<<20))
		scan.Buffer(make([]byte, 4096), 1<<20)
		for scan.Scan() {
			line, ok := strings.CutPrefix(scan.Text(), "data:")
			if !ok {
				continue
			}
			var event struct {
				Type string
				Item struct{ Type string }
			}
			if json.Unmarshal([]byte(line), &event) != nil {
				return
			}
			switch event.Type {
			case "response.created", "response.completed":
			case "response.output_item.done":
				if event.Item.Type != "message" && event.Item.Type != "reasoning" {
					return
				}
			default:
				continue
			}
			if _, e = fmt.Fprintf(w, "data:%s\n\n", line); e != nil {
				return
			}
			if event.Type == "response.completed" {
				return
			}
		}
	})
}

func RunCodex(ctx context.Context, p Provider, key, prompt string, limit int, allowed func() bool, emit func(string) error) (int, int, error) {
	if key == "" || !codexModel.MatchString(p.Model) || limit < 16 || limit > 16384 {
		return 0, 0, badCodex
	}
	if ctx.Err() != nil {
		return 0, 0, ctx.Err()
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return 0, 0, badCodex
	}
	token := store.NewID()
	server := http.Server{Handler: CodexGateway(ctx, p, key, prompt, token, limit, allowed), ReadHeaderTimeout: 5 * time.Second}
	defer server.Close()
	go server.Serve(listener)
	dir, e := os.MkdirTemp("", "heartpen-codex-")
	if e != nil {
		return 0, 0, badCodex
	}
	defer os.RemoveAll(dir)
	// 只执行校验过的副本，避免原路径被替换或加载同目录的第三方程序。
	exe := filepath.Join(dir, "codex.exe")
	file, e := os.OpenFile(exe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return 0, 0, badCodex
	}
	e = checkCodex(p.CLI, file)
	if file.Close() != nil || e != nil {
		return 0, 0, badCodex
	}
	home := filepath.Join(dir, "home")
	work := filepath.Join(dir, "work")
	if os.Mkdir(home, 0700) != nil || os.Mkdir(work, 0700) != nil {
		return 0, 0, badCodex
	}
	args := []string{"--no-daemon", "exec", "--json", "--ephemeral", "--ignore-user-config", "--ignore-rules", "--skip-git-repo-check", "--strict-config", "--sandbox", "read-only", "--model", p.Model,
		"-c", "approval_policy=never", "-c", "web_search=disabled", "-c", "mcp_servers={}", "-c", "project_doc_max_bytes=0", "-c", "shell_environment_policy.inherit=none",
		"-c", "model_provider=heartpen", "-c", fmt.Sprintf(`model_providers.heartpen={name="HeartPen",base_url="http://%s",env_key="HEARTPEN_CODEX_KEY",wire_api="responses",request_max_retries=0,stream_max_retries=0}`, listener.Addr())}
	for _, flag := range strings.Fields("goals default_mode_request_user_input apps plugins hooks shell_tool unified_exec multi_agent multi_agent_v2 code_mode js_repl browser_use computer_use image_generation view_image memories tool_search exec_permission_approvals unbounded_connection_retries shell_snapshot daemon_auto_start") {
		args = append(args, "--disable", flag)
	}
	cmd := exec.CommandContext(ctx, exe, append(args, "-")...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Dir = work
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "USERPROFILE=" + home, "HOME=" + home, "CODEX_HOME=" + home, "TEMP=" + dir, "TMP=" + dir, "HEARTPEN_CODEX_KEY=" + token}
	cmd.Stdin = strings.NewReader(prompt)
	cmd.WaitDelay = 2 * time.Second
	stdout, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		return 0, 0, badCodex
	}
	in, out, e := CodexReply(stdout, emit)
	if e != nil {
		cmd.Process.Kill()
	}
	wait := cmd.Wait()
	if ctx.Err() != nil {
		return in, out, ctx.Err()
	}
	if e != nil {
		return in, out, e
	}
	if wait != nil {
		return in, out, badCodex
	}
	return in, out, nil
}

func CodexReply(r io.Reader, emit func(string) error) (int, int, error) {
	fail := errors.New("Codex 响应异常或隔离失败，请核对授权与用量，重发可能重复计费")
	scan := bufio.NewScanner(io.LimitReader(r, 8<<20))
	scan.Buffer(make([]byte, 4096), 1<<20)
	var text string
	var in, out int
	done := false
	for scan.Scan() {
		var f struct {
			Type  string
			Item  struct{ Type, Text, Phase, Message string }
			Usage struct {
				Input  int `json:"input_tokens"`
				Output int `json:"output_tokens"`
			}
		}
		if json.Unmarshal(scan.Bytes(), &f) != nil || done {
			return 0, 0, fail
		}
		switch f.Type {
		case "thread.started", "turn.started":
		case "item.started", "item.completed":
			if f.Item.Type == "error" && strings.HasPrefix(f.Item.Message, "Model metadata for ") {
				continue
			}
			if f.Item.Type != "agent_message" && f.Item.Type != "reasoning" {
				return 0, 0, fail
			}
			if f.Type == "item.completed" && f.Item.Type == "agent_message" && f.Item.Phase != "commentary" {
				text = f.Item.Text
			}
		case "turn.completed":
			done = true
			in, out = f.Usage.Input, f.Usage.Output
		default:
			return 0, 0, fail
		}
	}
	if scan.Err() != nil || !done || strings.TrimSpace(text) == "" {
		return 0, 0, fail
	}
	return in, out, emit(text)
}
