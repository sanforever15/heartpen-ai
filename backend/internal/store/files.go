package store

import (
	"errors"
	"io"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func ReadLimited(path string, limit int64) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("文件过大，请分批处理")
	}
	return data, e
}

func (a *State) WriteFile(name, ext string, data []byte) (bool, error) {
	path, e := runtime.SaveFileDialog(a.Ctx, runtime.SaveDialogOptions{Title: "另存为新文件", DefaultFilename: name + ext, Filters: []runtime.FileFilter{{DisplayName: "作品文件", Pattern: "*" + ext}}})
	if e != nil || path == "" {
		return false, e
	}
	return WriteNewFile(path, ext, data)
}

func WriteNewFile(path, ext string, data []byte) (bool, error) {
	if !strings.HasSuffix(strings.ToLower(path), ext) {
		path += ext
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return false, errors.New("无法创建文件，请选择未使用的文件名")
	}
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		os.Remove(path)
		return false, e
	}
	return true, nil
}
