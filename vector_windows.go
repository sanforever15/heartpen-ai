package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

//go:embed python/vector.py
var vectorWorker string
var errVector = errors.New("无法运行中文向量模型，请检查向量模型目录、Python 和 ONNX Runtime。可切换为本地字词检索")

func vectorRank(ctx context.Context, dir string, notes []LibraryNote, q string) ([]LibraryNote, error) {
	if len(notes) == 0 {
		return []LibraryNote{}, nil
	}
	dir, e := filepath.Abs(dir)
	if e != nil {
		return nil, e
	}
	if _, e = os.Stat(filepath.Join(dir, "model.onnx")); e != nil {
		return nil, errVector
	}
	// ponytail: 大库先用本地字词召回候选，超过 256 张后再按需考虑持久化向量索引。
	if len(notes) > 256 {
		pool := rankNotes(notes, q)
		if len(pool) > 256 {
			pool = pool[:256]
		}
		seen := map[string]bool{}
		for _, n := range pool {
			seen[n.ID] = true
		}
		for _, n := range notes {
			if len(pool) >= 256 {
				break
			}
			if !seen[n.ID] {
				pool = append(pool, n)
			}
		}
		notes = pool
	}
	texts := make([]string, len(notes))
	var exact []int
	for i, n := range notes {
		text := n.Title + " " + n.Evidence + " " + n.Body
		if strings.Contains(strings.ToLower(text), strings.ToLower(q)) && len(exact) < 20 {
			exact = append(exact, i)
		}
		r := []rune(text)
		// 每张卡只送一段给模型。长卡先从重叠片段中定位最相关的上下文。
		texts[i] = string(r[:min(len(r), 240)])
		if len(r) > 240 {
			var parts []LibraryNote
			for start := 0; start < len(r); start += 180 {
				parts = append(parts, LibraryNote{Body: string(r[start:min(start+240, len(r))])})
				if start+240 >= len(r) {
					break
				}
			}
			if best := rankNotes(parts, q); len(best) > 0 {
				texts[i] = best[0].Body
			}
		}
	}
	job := newID()
	data, e := json.Marshal(map[string]any{"v": 1, "jobId": job, "query": q, "notes": texts})
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python", "-I", "-X", "utf8", "-c", vectorWorker, dir)
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir()}
	cmd.Dir = os.TempDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = bytes.NewReader(data)
	raw, e := cmd.Output()
	var result struct {
		Job   string `json:"jobId"`
		Order []int  `json:"order"`
	}
	if e != nil || len(raw) > 4096 || json.Unmarshal(raw, &result) != nil || result.Job != job || len(result.Order) != min(20, len(notes)) {
		return nil, errVector
	}
	seen := map[int]bool{}
	for _, i := range result.Order {
		if i < 0 || i >= len(notes) || seen[i] {
			return nil, errVector
		}
		seen[i] = true
	}
	ranked := make([]LibraryNote, 0, len(result.Order))
	clear(seen)
	for _, i := range append(exact, result.Order...) {
		if !seen[i] && len(ranked) < 20 {
			seen[i] = true
			ranked = append(ranked, notes[i])
		}
	}
	return ranked, nil
}

func (a *App) VectorNotes(book, q string) ([]LibraryNote, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 512 {
		return nil, errors.New("请输入 1 至 512 字节的检索词")
	}
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	j := &a.library
	j.Lock()
	if j.stopped {
		j.Unlock()
		return nil, errVector
	}
	if j.stopVector != nil {
		j.stopVector()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	j.stopVector = cancel
	j.wg.Add(1)
	j.Unlock()
	defer j.wg.Done()
	defer cancel()
	notes, e := a.SearchNotes(book, "")
	if e != nil {
		return nil, e
	}
	ranked, e := vectorRank(ctx, filepath.Join(filepath.Dir(exe), "向量模型"), notes, q)
	if e != nil {
		return nil, e
	}
	return a.validNotes(book, ranked)
}
