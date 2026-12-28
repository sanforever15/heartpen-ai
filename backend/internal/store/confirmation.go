package store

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
	Token             string
	target            []string
	version, external int64
	Expires           time.Time
}

func (c *confirmation) Issue(tx *sql.Tx, target ...string) (string, error) {
	c.Lock()
	defer c.Unlock()
	c.Token = ""
	if err := tx.QueryRow("SELECT total_changes(),data_version FROM pragma_data_version").Scan(&c.version, &c.external); err != nil {
		return "", err
	}
	c.Token, c.target, c.Expires = NewID(), target, time.Now().Add(2*time.Minute)
	return c.Token, nil
}

func (c *confirmation) Consume(tx *sql.Tx, token string, target ...string) error {
	c.Lock()
	defer c.Unlock()
	invalid := errors.New("确认已失效或作品有变动，请重新预览")
	if token == "" || token != c.Token {
		return invalid
	}
	c.Token = ""
	if !slices.Equal(c.target, target) || !time.Now().Before(c.Expires) {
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
