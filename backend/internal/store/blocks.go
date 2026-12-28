package store

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

var chapterNumber = regexp.MustCompile(`(?i)^(?:第[〇零一二三四五六七八九十百千万两0-9０-９]+[章节回卷部]|chapter[\s　]+[0-9０-９]+)(?:$|[\s　:：—–-])`)
var markdownHeading = regexp.MustCompile(`^#{1,6}[ \t]+`)

// 只跳过标题前的空白。单独的一级书名后紧跟多个二级章节时，按二级分章。
func ChapterText(text string) (string, int) {
	trimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
	first, rest, _ := strings.Cut(trimmed, "\n")
	if ChapterTitle(first, 0) != "" {
		text = trimmed
	}
	if title := ChapterTitle(first, 1); title != "" && !chapterNumber.MatchString(title) {
		rest = strings.TrimLeftFunc(rest, unicode.IsSpace)
		next, _, _ := strings.Cut(rest, "\n")
		if ChapterTitle(next, 2) != "" {
			count := 0
			for line := range strings.SplitSeq(rest, "\n") {
				if ChapterTitle(line, 1) != "" {
					return text, 1
				}
				if ChapterTitle(line, 2) != "" {
					count++
				}
			}
			if count >= 2 {
				return rest, 2
			}
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if ChapterTitle(line, 0) != "" {
			return text, len(line) - len(strings.TrimLeft(line, "#"))
		}
	}
	return text, 0
}

func ChapterTitle(line string, level int) string {
	line = strings.TrimSpace(line)
	if prefix := markdownHeading.FindString(line); prefix != "" && len(line)-len(prefix) <= 1024 {
		if level != 0 && len(strings.TrimSpace(prefix)) != level {
			return ""
		}
		return strings.TrimPrefix(line, prefix)
	}
	if level == 0 && len(line) <= 512 && chapterNumber.MatchString(line) && !strings.HasSuffix(line, "。") {
		return line
	}
	return ""
}

type Block struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func EncodeBlocks(blocks []Block) (string, int, error) {
	words, err := validateBlocks(blocks)
	if err != nil {
		return "", 0, err
	}
	data, err := json.Marshal(blocks)
	return string(data), words, err
}

func validateBlocks(blocks []Block) (int, error) {
	words := 0
	seen := map[string]bool{}
	if len(blocks) < 1 || len(blocks) > 100000 {
		return 0, errors.New("INVALID_INPUT 段落数量无效，请分章")
	}
	size := 0
	for _, b := range blocks {
		size += len(b.Text)
		if strings.TrimSpace(b.ID) == "" || len(b.ID) > 128 || seen[b.ID] || size > 16<<20 {
			return 0, errors.New("INVALID_INPUT 段落标识无效、重复或单章超过 16 MB")
		}
		seen[b.ID] = true
		for _, r := range b.Text {
			if !unicode.IsSpace(r) {
				words++
			}
		}
	}
	return words, nil
}

func DecodeBlocks(raw string, words *int) ([]Block, error) {
	// 空字符串是合法的空白段落，缺失字段和 null 则不能当成空白。
	var stored []struct {
		ID   string  `json:"id"`
		Text *string `json:"text"`
	}
	if !utf8.ValidString(raw) || json.Unmarshal([]byte(raw), &stored) != nil {
		return nil, errors.New("正文格式错误")
	}
	blocks := make([]Block, len(stored))
	for i, b := range stored {
		if b.Text == nil {
			return nil, errors.New("段落缺少文本")
		}
		blocks[i] = Block{b.ID, *b.Text}
	}
	n, err := validateBlocks(blocks)
	if err != nil {
		return nil, err
	}
	if words != nil && n != *words {
		return nil, errors.New("正文字数与记录不符")
	}
	return blocks, nil
}

// 浏览器的 UTF-16 偏移不得切开代理对。
func ByteAt(s string, n int) int {
	for i, r := range s {
		if n == 0 {
			return i
		}
		n -= utf16.RuneLen(r)
		if n < 0 {
			return -1
		}
	}
	if n == 0 {
		return len(s)
	}
	return -1
}
