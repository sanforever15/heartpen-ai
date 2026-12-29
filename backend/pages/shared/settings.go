package shared

import (
	"encoding/json"
	"errors"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/models"
)

type Shared struct {
	Store    *store.State
	Creation *creation.Creation
	Models   *models.Models
}

func (a *Shared) SavePreferences(p store.Preferences) error {
	if p.FontSize < 12 || p.FontSize > 36 || p.LineHeight < 1 || p.LineHeight > 3 {
		return errors.New("字号或行距超出范围")
	}
	data, e := json.Marshal(p)
	if e != nil {
		return e
	}
	_, e = a.Store.DB.Exec("UPDATE preferences SET data=? WHERE id=1", string(data))
	if e == nil && p.Offline {
		a.Creation.Library.CancelCatalog("")
		models.StopModels(a.Models)
	}
	return e
}

func (a *Shared) GetPreferences() (store.Preferences, error) { return a.Store.GetPreferences() }
