package models

import (
	"database/sql"
	"errors"
	"time"

	"heartpen-ai/internal/store"
)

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

func (a *Models) SetBudget(currency string, amount float64, hard bool) error {
	a.Jobs.Lock()
	defer a.Jobs.Unlock()
	if e := InitModels(a); e != nil {
		return e
	}
	if (currency != "CNY" && currency != "USD") || !(amount >= 0 && amount <= 1e9) {
		return errors.New("预算无效")
	}
	_, e := a.Store.DB.Exec("INSERT OR REPLACE INTO model_budget VALUES(?,?,?)", currency, amount, hard)
	return e
}

// 保留原始回执和估价，人工核对只能追加一次，与预算预留共用同一把锁。
func (a *Models) ReconcileUsage(id, currency string, amount float64) error {
	if id == "" || len(id) > 128 || (currency != "CNY" && currency != "USD") || !(amount >= 0 && amount <= 1e9) {
		return errors.New("请检查请求编号、币种和实付金额")
	}
	a.Jobs.Lock()
	defer a.Jobs.Unlock()
	if e := InitModels(a); e != nil {
		return e
	}
	r, e := a.Store.DB.Exec(`INSERT INTO model_payments(id,paid,checked) SELECT id,?,? FROM model_usage
 WHERE id=? AND currency=? AND status IN ('待核对','已回执') ON CONFLICT(id) DO NOTHING`, amount, store.NowText(), id, currency)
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

func (a *Models) QueryUsage() (v AIAccount, e error) {
	if e = InitModels(a); e != nil {
		return
	}
	v.Budgets = map[string]AIBudget{}
	v.Rows = []AIUsage{}
	for _, cur := range []string{"CNY", "USD"} {
		var b AIBudget
		e = a.Store.DB.QueryRow("SELECT amount,hard FROM model_budget WHERE currency=?", cur).Scan(&b.Amount, &b.Hard)
		if e != nil && e != sql.ErrNoRows {
			return
		}
		v.Budgets[cur] = b
	}
	rows, e := a.Store.DB.Query("SELECT u.*,paid,coalesce(checked,'') FROM model_usage u LEFT JOIN model_payments USING(id) WHERE stamp>=? ORDER BY u.rowid DESC", time.Now().Format("2006-01"))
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

func (p Provider) Price(in, out int) *float64 {
	if p.Input == nil || p.Output == nil {
		return nil
	}
	cost := (float64(in)**p.Input + float64(out)**p.Output) / 1e6
	return &cost
}

// 预留时持有模型锁。回执不明时保留预留额。
func Reserve(a *Models, id, project, task string, p Provider, in, out int) error {
	var cap float64
	now := time.Now()
	e := a.Store.DB.QueryRow(`SELECT amount FROM model_budget WHERE currency=? AND hard=1`, p.Currency).Scan(&cap)
	cost := p.Price(in, out)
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
		e = a.Store.DB.QueryRow(`SELECT total(coalesce(paid,cost)),count(*)-count(coalesce(paid,cost))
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
	_, e = a.Store.DB.Exec(`INSERT INTO model_usage VALUES(?,?,?,?,?,?,'预留',?,?,?)`, id, project, now.Format("2006-01-02 15:04:05"), p.Name+" · "+p.Model, task, p.Currency, cost, in, out)
	return e
}

func Settle(a *Models, id string, p Provider, in, out int) error {
	if in <= 0 || out <= 0 || in > 1e9 || out > 1e9 {
		_, e := a.Store.DB.Exec("UPDATE model_usage SET status='待核对' WHERE id=?", id)
		return e
	}
	_, e := a.Store.DB.Exec("UPDATE model_usage SET status='已回执',cost=?,input=?,output=? WHERE id=?", p.Price(in, out), in, out, id)
	return e
}
