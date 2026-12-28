package main

import (
	"encoding/json"
	"errors"
)

func (a *App) GetPreferences() (p Preferences, e error) {
	var s string
	if e = a.db.QueryRow("SELECT data FROM preferences WHERE id=1").Scan(&s); e == nil {
		e = json.Unmarshal([]byte(s), &p)
	}
	return
}
func (a *App) offline() bool { p, e := a.GetPreferences(); return e != nil || p.Offline }
func (a *App) SavePreferences(p Preferences) error {
	if p.FontSize < 12 || p.FontSize > 36 || p.LineHeight < 1 || p.LineHeight > 3 {
		return errors.New("字号或行距超出范围")
	}
	data, e := json.Marshal(p)
	if e != nil {
		return e
	}
	_, e = a.db.Exec("UPDATE preferences SET data=? WHERE id=1", string(data))
	if e == nil && p.Offline {
		a.stopModels()
	}
	return e
}
