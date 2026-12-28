package main

import (
	"errors"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
)

type Reader struct{ app *desktop.App }

func (r *Reader) RecoveryReason() string { return r.app.Store.Recovery }

func (r *Reader) PickFolder() (bool, error) {
	a := r.app
	if a.Store.Recovery == "" {
		return false, errors.New("仅启动恢复时可选择目录")
	}
	path, e := runtime.OpenDirectoryDialog(a.Store.Ctx, runtime.OpenDialogOptions{Title: "只读打开作品库所在目录"})
	if e != nil || path == "" {
		return false, e
	}
	files, e := os.ReadDir(path)
	if e != nil {
		return false, e
	}
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".db")
		if ok && store.ValidBook.MatchString(id) && !f.IsDir() {
			a.Store.Mu.Lock()
			defer a.Store.Mu.Unlock()
			for _, db := range a.Store.Books {
				db.Close()
			}
			clear(a.Store.Books)
			a.Store.Root = path
			return true, nil
		}
	}
	return false, errors.New("该目录没有心笔作品库，请选择含作品数据库的文件夹")
}

func (r *Reader) ListProjects() ([]creation.Project, error) { return r.app.ListProjects() }

func (r *Reader) ListSections(p string) ([]creation.Section, error) { return r.app.ListSections(p) }

func (r *Reader) ReadChapter(p, c string) (creation.Chapter, error) {
	return creation.LoadChapter(r.app.Creation, p, c)
}

func (r *Reader) ExportProject(p, c string, md bool) (bool, error) {
	return r.app.ExportProject(p, c, md)
}
