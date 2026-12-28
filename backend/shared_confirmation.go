package main

import (
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"
)

// 单写窗口只保留最新一次预览。事务内复查本连接和其他连接的修改。
type confirmation struct {
	sync.Mutex
	token             string
	target            []string
	version, external int64
	expires           time.Time
}

func (c *confirmation) issue(tx *sql.Tx, target ...string) (string, error) {
	c.Lock()
	defer c.Unlock()
	c.token = ""
	if err := tx.QueryRow("SELECT total_changes(),data_version FROM pragma_data_version").Scan(&c.version, &c.external); err != nil {
		return "", err
	}
	c.token, c.target, c.expires = newID(), target, time.Now().Add(2*time.Minute)
	return c.token, nil
}

func (c *confirmation) consume(tx *sql.Tx, token string, target ...string) error {
	c.Lock()
	defer c.Unlock()
	invalid := errors.New("确认已失效或作品有变动，请重新预览")
	if token == "" || token != c.token {
		return invalid
	}
	c.token = ""
	if !slices.Equal(c.target, target) || !time.Now().Before(c.expires) {
		return invalid
	}
	var same bool
	if err := tx.QueryRow("SELECT total_changes()=? AND data_version=? FROM pragma_data_version", c.version, c.external).Scan(&same); err != nil {
		return err
	}
	if !same {
		return invalid
	}
	return nil
}
