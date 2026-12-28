//go:build production || dev || bindings

package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"heartpen-ai/internal/desktop"
)

type App struct{ *desktop.App }

//go:embed all:dist
var assets embed.FS

func main() {
	root, e := os.UserConfigDir()
	if e != nil {
		log.Fatal(e)
	}
	a := desktop.OpenDesktop(filepath.Join(root, "心笔AI"))
	defer desktop.Close(a)
	if e = wails.Run((&App{a}).window()); e != nil {
		log.Print(e)
	}
}

func (a *App) window() *options.App {
	var ready, done atomic.Bool
	var api any = a
	title := "心笔AI · 启动中"
	if a.Store.ReadOnly {
		api = &Reader{app: a.App}
		title = "心笔AI · 只读"
	}
	return &options.App{
		Title: title, Width: 1360, Height: 880, MinWidth: 1000, MinHeight: 650,
		AssetServer: &assetserver.Options{Assets: assets},
		OnStartup: func(ctx context.Context) {
			a.Store.Ctx = ctx
			runtime.EventsOn(ctx, "editor:ready", func(...any) {
				if !a.Store.ReadOnly {
					ready.Store(true)
					runtime.WindowSetTitle(ctx, "心笔AI")
				}
			})
			runtime.EventsOn(ctx, "editor:closed", func(...any) { done.Store(true); runtime.Quit(ctx) })
		},
		OnBeforeClose: func(ctx context.Context) bool {
			if done.Load() || !ready.Load() {
				return false
			}
			runtime.EventsEmit(ctx, "editor:flush")
			return true
		},
		Bind: []interface{}{api},
	}
}
