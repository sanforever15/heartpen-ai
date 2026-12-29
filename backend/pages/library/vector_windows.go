package library

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"heartpen-ai/internal/store"
	"heartpen-ai/python"
)

var errVector = errors.New("无法运行中文向量模型，请检查向量模型目录、Python 和 ONNX Runtime。可切换为本地字词检索")

func VectorRank(ctx context.Context, dir string, notes []LibraryNote, q string) ([]LibraryNote, error) {
	if len(notes) == 0 {
		return []LibraryNote{}, nil
	}
	// ponytail: 大库先用本地字词召回候选，超过 256 张后再按需考虑持久化向量索引。
	if len(notes) > 256 {
		pool := RankNotes(notes, q)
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
			if best := RankNotes(parts, q); len(best) > 0 {
				texts[i] = best[0].Body
			}
		}
	}
	result, e := vectorJob(ctx, dir, texts, q, 0)
	if e != nil || len(result.Order) != min(20, len(notes)) {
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

type vectorReply struct {
	Job    string      `json:"jobId"`
	Order  []int       `json:"order"`
	Scores [][]float64 `json:"scores"`
}

func vectorJob(ctx context.Context, dir string, texts []string, q string, split int) (*vectorReply, error) {
	dir, e := filepath.Abs(dir)
	if e != nil {
		return nil, e
	}
	if _, e = os.Stat(filepath.Join(dir, "model.onnx")); e != nil {
		return nil, errVector
	}
	job := store.NewID()
	data, e := json.Marshal(map[string]any{"v": 1, "jobId": job, "query": q, "notes": texts, "split": split})
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python", "-I", "-X", "utf8", "-c", python.VectorWorker, dir)
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir()}
	cmd.Dir = os.TempDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = bytes.NewReader(data)
	raw, e := cmd.Output()
	var result vectorReply
	if e != nil || len(raw) > 65536 || json.Unmarshal(raw, &result) != nil || result.Job != job {
		return nil, errVector
	}
	return &result, nil
}

func PassageScores(ctx context.Context, dir string, refs, lines []string) ([][]float64, error) {
	if len(refs) == 0 || len(lines) == 0 || len(refs) > 80 || len(lines) > 64 {
		return nil, errVector
	}
	reply, err := vectorJob(ctx, dir, append(refs, lines...), "", len(refs))
	if err != nil || len(reply.Scores) != len(refs) {
		return nil, errVector
	}
	for _, row := range reply.Scores {
		if len(row) != len(lines) {
			return nil, errVector
		}
		for _, score := range row {
			if score < -1 || score > 1 {
				return nil, errVector
			}
		}
	}
	return reply.Scores, nil
}

func (a *Library) VectorNotes(book, q string) ([]LibraryNote, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 512 {
		return nil, errors.New("请输入 1 至 512 字节的检索词")
	}
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	j := &a.jobs
	j.Lock()
	if j.stopped {
		j.Unlock()
		return nil, errVector
	}
	if j.stopVector != nil {
		j.stopVector()
	}
	ctx, cancel := context.WithCancel(a.Store.Ctx)
	j.stopVector = cancel
	j.wg.Add(1)
	j.Unlock()
	defer j.wg.Done()
	defer cancel()
	notes, e := a.SearchNotes(book, "")
	if e != nil {
		return nil, e
	}
	ranked, e := VectorRank(ctx, filepath.Join(filepath.Dir(exe), "向量模型"), notes, q)
	if e != nil {
		return nil, e
	}
	return a.validNotes(book, ranked)
}
