package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Archive struct {
	Format int
	Book   Project
	Rows   map[string][][]any
}

// 固定清单排除密钥、素材、索引与模型会话。恢复时仅重建应用定义的表。
var archiveTables = []string{"sections", "drafts", "revisions", "story_entries", "story_merges", "story_finals", "summaries", "story_jobs"}

const maxArchive = 128 << 20

func (a *App) archive(id string) ([]byte, error) {
	p, e := a.metadata(id)
	if e != nil {
		return nil, e
	}
	db, e := a.project(id)
	if e != nil {
		return nil, e
	}
	tx, e := db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	data := Archive{1, p, map[string][][]any{}}
	for _, name := range archiveTables {
		rows, e := tx.Query("SELECT * FROM " + name)
		if e != nil {
			return nil, e
		}
		cols, e := rows.Columns()
		if e != nil {
			rows.Close()
			return nil, e
		}
		for rows.Next() {
			values := make([]any, len(cols))
			args := make([]any, len(cols))
			for i := range args {
				args[i] = &values[i]
			}
			if e = rows.Scan(args...); e != nil {
				rows.Close()
				return nil, e
			}
			data.Rows[name] = append(data.Rows[name], values)
		}
		if e = rows.Err(); e != nil {
			return nil, e
		}
	}
	raw, e := json.Marshal(data)
	if e != nil {
		return nil, e
	}
	if len(raw)+65 > maxArchive {
		return nil, errors.New("作品归档超过 128 MB，请分章导出")
	}
	return append([]byte(fmt.Sprintf("%x\n", sha256.Sum256(raw))), raw...), nil
}
func verify(data []byte) (ar Archive, e error) {
	if len(data) <= 65 || len(data) > maxArchive {
		return ar, errors.New("备份大小异常")
	}
	sum := sha256.Sum256(data[65:])
	if string(data[:64]) != hex.EncodeToString(sum[:]) || data[64] != '\n' {
		return ar, errors.New("备份校验失败")
	}
	if e = json.Unmarshal(data[65:], &ar); e != nil || ar.Format != 1 || !validProject(ar.Book) {
		return ar, errors.New("备份格式不兼容")
	}
	return ar, nil
}
func (a *App) restore(data []byte) (Project, error) {
	ar, e := verify(data)
	if e != nil {
		return Project{}, e
	}
	ar.Book.Title += "（恢复）"
	return a.create(ar.Book, func(tx *sql.Tx) error {
		for _, name := range archiveTables {
			for _, row := range ar.Rows[name] {
				if len(row) == 0 || len(row) > 32 {
					return errors.New("备份字段错误")
				}
				if _, e := tx.Exec("INSERT INTO "+name+" VALUES(?"+strings.Repeat(",?", len(row)-1)+")", row...); e != nil {
					return e
				}
			}
		}
		if len(ar.Rows["sections"]) != len(ar.Rows["drafts"]) {
			return errors.New("章节不完整")
		}
		for _, table := range []string{"drafts", "revisions"} {
			rows, e := tx.Query("SELECT blocks_json FROM " + table)
			if e != nil {
				return e
			}
			for rows.Next() {
				var raw string
				var b []Block
				if e = rows.Scan(&raw); e != nil || json.Unmarshal([]byte(raw), &b) != nil {
					rows.Close()
					return errors.New("正文格式错误")
				}
				if _, _, e = encodeBlocks(b); e != nil {
					rows.Close()
					return e
				}
			}
			if e = rows.Err(); e != nil {
				return e
			}
		}
		_, e := chapterRow(tx, ar.Book.LastID)
		return e
	})
}
func readLimited(path string, limit int64) ([]byte, error) {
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
func (a *App) writeFile(name, ext string, data []byte) (bool, error) {
	path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "另存为新文件", DefaultFilename: name + ext, Filters: []runtime.FileFilter{{DisplayName: "作品文件", Pattern: "*" + ext}}})
	if e != nil || path == "" {
		return false, e
	}
	return writeNewFile(path, ext, data)
}
func writeNewFile(path, ext string, data []byte) (bool, error) {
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
func (a *App) CreateBackup(id string) (bool, error) {
	data, e := a.archive(id)
	if e != nil {
		return false, e
	}
	if _, e = verify(data); e != nil {
		return false, e
	}
	return a.writeFile("心笔作品备份", ".heartpen", data)
}
func (a *App) RestoreBackup() (Project, error) {
	path, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "恢复到新作品", Filters: []runtime.FileFilter{{DisplayName: "心笔备份", Pattern: "*.heartpen"}}})
	if e != nil || path == "" {
		return Project{}, e
	}
	data, e := readLimited(path, maxArchive)
	if e != nil {
		return Project{}, e
	}
	return a.restore(data)
}
func (a *App) ExportProject(id, cid string, markdown bool) (bool, error) {
	list, e := a.ListSections(id)
	if e != nil {
		return false, e
	}
	var text strings.Builder
	ext := ".txt"
	if markdown {
		ext = ".md"
	}
	for _, s := range list {
		if cid != "" && s.ID != cid {
			continue
		}
		c, e := a.readChapter(id, s.ID)
		if e != nil {
			return false, e
		}
		if markdown {
			text.WriteString("## ")
		}
		text.WriteString(c.Title + "\n")
		for _, b := range c.Blocks {
			text.WriteString(b.Text + "\n")
		}
		text.WriteString("\n")
	}
	if text.Len() == 0 {
		return false, errors.New("没有选择章节")
	}
	return a.writeFile("心笔正文", ext, []byte(text.String()))
}
func (a *App) SaveCopy(text string) (bool, error) {
	return a.writeFile("待保存草稿", ".txt", []byte(text))
}

var heading = regexp.MustCompile(`(?i)^(#{1,4}\s+|第[零〇一二三四五六七八九十百千万两0-9]+[章回节]|chapter\s+[0-9]+)`)

func splitText(text string, split bool) ([]Section, [][]Block, error) {
	if len(text) > 32<<20 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) || strings.TrimSpace(text) == "" {
		return nil, nil, errors.New("文件为空、超过 32 MB 或编码有误")
	}
	var sections []Section
	var blocks [][]Block
	for _, line := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n"), "\r", "\n"), "\n") {
		title := split && len(line) <= 512 && heading.MatchString(strings.TrimSpace(line))
		if title || len(sections) == 0 {
			name := "正文"
			if title {
				name = line
			}
			sections = append(sections, Section{Title: name})
			blocks = append(blocks, nil)
			if title {
				continue
			}
		}
		i := len(blocks) - 1
		blocks[i] = append(blocks[i], Block{newID(), line})
	}
	for i := range sections {
		if len(blocks[i]) == 0 {
			blocks[i] = []Block{{newID(), ""}}
		}
	}
	return sections, blocks, nil
}
func (a *App) PreviewImport(enc string) (string, error) {
	path, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择旧稿", Filters: []runtime.FileFilter{{DisplayName: "小说正文", Pattern: "*.txt;*.md"}}})
	if e != nil || path == "" {
		return "", e
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".txt" && ext != ".md" {
		return "", errors.New("仅支持 TXT 和 Markdown")
	}
	data, e := readLimited(path, 32<<20)
	if e != nil {
		return "", e
	}
	switch enc {
	case "GBK":
		data, e = simplifiedchinese.GBK.NewDecoder().Bytes(data)
	case "Big5":
		data, e = traditionalchinese.Big5.NewDecoder().Bytes(data)
	case "UTF-8":
	default:
		return "", errors.New("编码不支持")
	}
	if e != nil || !utf8.Valid(data) {
		return "", errors.New("请检查文件编码")
	}
	return string(data), nil
}
func (a *App) CommitImport(p Project, text string, split bool) (Project, error) {
	s, b, e := splitText(text, split)
	if e != nil {
		return Project{}, e
	}
	return a.newStory(p, s, b)
}
