package store

import (
	"encoding/json"
)

func (a *State) GetPreferences() (p Preferences, e error) {
	var s string
	if e = a.DB.QueryRow("SELECT data FROM preferences WHERE id=1").Scan(&s); e == nil {
		e = json.Unmarshal([]byte(s), &p)
	}
	return
}

func (a *State) Offline() bool { p, e := a.GetPreferences(); return e != nil || p.Offline }
