package models

import (
	"errors"
	"strings"
	"time"

	"heartpen-ai/internal/store"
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
	PlanCount  int          `json:"planCount,omitempty"`
	Observer   string       `json:"observer"`
	Selection  *AISelection `json:"selection"`
	Refs       []string     `json:"refs"`
	Text       string       `json:"text"`
	Thread     string       `json:"thread"`
	History    bool         `json:"history"`
	OnlyTurns  []string     `json:"onlyTurns,omitempty"`
	Recall     string       `json:"recall"`
	SkipPlan   bool         `json:"skipPlan,omitempty"`
}

type HistoryTurn struct {
	ID          string `json:"id"`
	Task        string `json:"task"`
	Instruction string `json:"instruction"`
	Reply       string `json:"reply"`
}

type AIPreview struct {
	ID           string            `json:"id"`
	Token        string            `json:"token"`
	Request      AIRequest         `json:"request"`
	Prompt       string            `json:"prompt"`
	Destination  string            `json:"destination"`
	Input        int               `json:"input"`
	Cost         *float64          `json:"cost"`
	Currency     string            `json:"currency"`
	Expires      time.Time         `json:"-"`
	Turns        int               `json:"turns"`
	HistoryTurns []HistoryTurn     `json:"historyTurns,omitempty"`
	HistorySkips map[string]string `json:"historySkips,omitempty"`
	HistoryIDs   []string          `json:"-"`
	PriorText    string            `json:"-"`
	Clipped      bool              `json:"clipped"`
	Scope        string            `json:"-"`
}

func (s *AISelection) Locate(blocks []store.Block) (int, int, int, int, error) {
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
	from, to := store.ByteAt(blocks[i].Text, s.From), store.ByteAt(blocks[j].Text, s.To)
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

func (p Provider) InputBudget(output int) int {
	// ponytail: 没有厂商计数器时按 UTF-8 字节保守预留，不能切断选区、指令或授权材料。
	window := p.Window
	if window == 0 {
		window = 128000
	}
	if p.Channel == "local" && p.Model == "heartpen-qwen" {
		window = min(window, 8192)
	}
	return min(window-output-64, 128000)
}
