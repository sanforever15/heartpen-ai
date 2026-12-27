//go:build production || dev || bindings

package main

import (
	"context"
	"embed"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
)

//go:embed all:dist
var assets embed.FS

func main() {
	root, e := os.UserConfigDir()
	if e != nil {
		log.Fatal(e)
	}
	a, e := openApp(filepath.Join(root, "心笔AI"))
	if e != nil {
		log.Fatal(e)
	}
	defer a.close()
	if e = wails.Run(a.window()); e != nil {
		log.Print(e)
	}
}

func (a *App) window() *options.App {
	var ready, done atomic.Bool
	return &options.App{
		Title: "心笔AI", Width: 1360, Height: 880, MinWidth: 1000, MinHeight: 650,
		AssetServer:        &assetserver.Options{Assets: assets},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "heartpen-ai-desktop", OnSecondInstanceLaunch: func(_ options.SecondInstanceData) { runtime.WindowShow(a.ctx); runtime.WindowUnminimise(a.ctx) }},
		OnStartup: func(ctx context.Context) {
			a.ctx = ctx
			runtime.EventsOn(ctx, "editor:ready", func(...any) { ready.Store(true) })
			runtime.EventsOn(ctx, "editor:closed", func(...any) { done.Store(true); runtime.Quit(ctx) })
		},
		OnBeforeClose: func(ctx context.Context) bool {
			if done.Load() || !ready.Load() {
				return false
			}
			runtime.EventsEmit(ctx, "editor:flush")
			return true
		},
		Bind: []interface{}{a},
	}
}
