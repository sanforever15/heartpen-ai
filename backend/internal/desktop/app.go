package desktop

import (
	"context"
	"database/sql"
	"fmt"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/graph"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
	"heartpen-ai/pages/people"
	"heartpen-ai/pages/shared"
	"heartpen-ai/pages/world"
)

// 各页面共用同一份作品库和任务状态。只有页面上的公开方法绑定到桌面窗口。
type App struct {
	Store *store.State
	*creation.Creation
	*ai.AI
	*world.World
	*people.People
	*graph.Graph
	*library.Library
	*memory.Memory
	*models.Models
	*shared.Shared
}

func Open(root string) (*App, error) {
	s, err := store.Open(root)
	if err != nil {
		return nil, err
	}
	return assemble(s), nil
}

func assemble(s *store.State) *App {
	a := &App{Store: s}
	a.Models = &models.Models{Store: a.Store}
	a.Library = &library.Library{Store: a.Store, Models: a.Models}
	a.Creation = &creation.Creation{Store: a.Store, Library: a.Library, Models: a.Models}
	a.Graph = &graph.Graph{Store: a.Store}
	a.World = &world.World{Store: a.Store, Graph: a.Graph}
	a.People = &people.People{Store: a.Store}
	a.Memory = &memory.Memory{Store: a.Store}
	a.AI = &ai.AI{Store: a.Store, Creation: a.Creation, Models: a.Models}
	a.Shared = &shared.Shared{Store: a.Store, Creation: a.Creation, Models: a.Models}
	return a
}

func Close(a *App) {
	models.StopModels(a.Models)
	library.StopLibrary(a.Library)
	a.Store.Close()
}

func OpenDesktop(root string) *App {
	a, err := Open(root)
	if err == nil {
		if a.Store.ReadOnly {
			return a
		}
		if _, err = a.Store.GetPreferences(); err == nil {
			return a
		}
		Close(a)
		err = fmt.Errorf("无法读取应用偏好，请保留应用库并检查备份。%w", err)
	}
	return assemble(&store.State{Ctx: context.Background(), Root: root, Books: make(map[string]*sql.DB), ReadOnly: true, Recovery: err.Error()})
}
