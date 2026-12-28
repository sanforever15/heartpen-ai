package creation

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"heartpen-ai/internal/store"
)

var heading = regexp.MustCompile(`(?i)^(第[零〇一二三四五六七八九十百千万两0-9]+[章回节]|chapter\s+[0-9]+)`)
var markdownHeading = regexp.MustCompile(`^#{1,6}[ \t]+`)

func SplitText(text string, split bool) ([]Section, [][]store.Block, error) {
	if len(text) > 32<<20 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) || strings.TrimSpace(text) == "" {
		return nil, nil, errors.New("文件为空、超过 32 MB 或编码有误")
	}
	var sections []Section
	var blocks [][]store.Block
	text = strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n"), "\r", "\n")
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		prefix := markdownHeading.FindString(trimmed)
		title := split && (len(line) <= 512 && heading.MatchString(trimmed) || prefix != "" && len(trimmed)-len(prefix) <= 1024)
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
		blocks[i] = append(blocks[i], store.Block{ID: store.NewID(), Text: line})
	}
	for i := range sections {
		if split && markdownHeading.MatchString(strings.TrimSpace(sections[i].Title)) {
			sections[i].Title = markdownHeading.ReplaceAllString(strings.TrimSpace(sections[i].Title), "")
			// 导出时章间多写一个换行，末章还会拆出文件结束后的空串。
			b := blocks[i]
			if i == len(sections)-1 && len(b) > 0 && strings.HasSuffix(text, "\n") {
				b = b[:len(b)-1]
			}
			if len(b) > 0 && b[len(b)-1].Text == "" {
				b = b[:len(b)-1]
			}
			blocks[i] = b
		}
		if len(blocks[i]) == 0 {
			blocks[i] = []store.Block{{ID: store.NewID(), Text: ""}}
		}
	}
	return sections, blocks, nil
}

func (a *Creation) PreviewImport(enc string) (string, error) {
	path, e := runtime.OpenFileDialog(a.Store.Ctx, runtime.OpenDialogOptions{Title: "选择旧稿", Filters: []runtime.FileFilter{{DisplayName: "小说正文", Pattern: "*.txt;*.md"}}})
	if e != nil || path == "" {
		return "", e
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".txt" && ext != ".md" {
		return "", errors.New("仅支持 TXT 和 Markdown")
	}
	data, e := store.ReadLimited(path, 32<<20)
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

func (a *Creation) PreviewSections(text string, split bool) ([]Section, error) {
	sections, blocks, err := SplitText(text, split)
	if err != nil {
		return nil, err
	}
	for i, b := range blocks {
		if _, sections[i].Words, err = store.EncodeBlocks(b); err != nil {
			return nil, fmt.Errorf("第 %d 章：%w", i+1, err)
		}
	}
	return sections, nil
}

func (a *Creation) CommitImport(p Project, text string, split bool) (Project, error) {
	s, b, e := SplitText(text, split)
	if e != nil {
		return Project{}, e
	}
	return NewStory(a, p, s, b)
}
