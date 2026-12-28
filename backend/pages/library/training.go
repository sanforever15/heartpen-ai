package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"heartpen-ai/internal/store"
)

type TrainingPreview struct {
	Count  int    `json:"count"`
	Sample string `json:"sample"`
}

func (a *Library) trainingSource(book, source, revision string, export, load bool) ([]byte, error) {
	db, err := LibraryDB(a, book)
	if err != nil {
		return nil, err
	}
	var body, rights []byte
	var g SourceGrant
	err = db.QueryRow(`SELECT CASE WHEN ? THEN s.body END,g.rights FROM sources s JOIN grants g ON g.source_id=s.id WHERE s.id=? AND g.revision=? AND g.revoked=''`, load, source, revision).Scan(&body, &rights)
	if err != nil || json.Unmarshal(rights, &g) != nil || !g.valid() || !g.Local || !g.Training || export && !g.Export {
		return nil, errGrant
	}
	return body, nil
}

func (a *Library) trainingData(book, source, revision string, export bool) (TrainingPreview, []byte, error) {
	var info TrainingPreview
	body, err := a.trainingSource(book, source, revision, export, true)
	if err != nil {
		return info, nil, err
	}
	var chapters [][]string
	if json.Unmarshal(body, &chapters) != nil {
		return info, nil, errors.New("分章资料损坏")
	}
	var data bytes.Buffer
	enc := json.NewEncoder(&data)
	for _, paras := range chapters {
		if len(paras) == 0 {
			continue
		}
		info.Count++
		if info.Count == 1 {
			sample := []rune(strings.Join(paras, "\n"))
			info.Sample = string(sample[:min(len(sample), 200)])
		}
		if export {
			if err = enc.Encode(map[string]string{"text": strings.Join(paras, "\n")}); err != nil {
				return info, nil, err
			}
		}
	}
	if info.Count == 0 {
		return info, nil, errors.New("没有可用的训练正文")
	}
	return info, data.Bytes(), nil
}

func (a *Library) PreviewTraining(book, source, revision string) (TrainingPreview, error) {
	info, _, err := a.trainingData(book, source, revision, false)
	return info, err
}

func (a *Library) ExportTraining(book, source, revision string) (bool, error) {
	if _, err := a.trainingSource(book, source, revision, true, false); err != nil {
		return false, err
	}
	path, err := runtime.SaveFileDialog(a.Store.Ctx, runtime.SaveDialogOptions{Title: "另存训练数据", DefaultFilename: "心笔训练数据.jsonl", Filters: []runtime.FileFilter{{DisplayName: "训练数据", Pattern: "*.jsonl"}}})
	if err != nil || path == "" {
		return false, err
	}
	return WriteTraining(a, book, source, revision, path)
}

func WriteTraining(a *Library, book, source, revision, path string) (bool, error) {
	// 选定路径后重新读取授权，写盘期间与撤权互斥。
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	_, data, err := a.trainingData(book, source, revision, true)
	if err != nil {
		return false, err
	}
	return store.WriteNewFile(path, ".jsonl", data)
}
