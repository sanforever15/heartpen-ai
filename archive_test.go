package main

import (
	"bytes"
	"testing"
)

func TestArchive(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	manuscript := "第一章 甲\r\n小雨\r\n\r\n第二章 乙\r\n放晴"
	s, b, e := splitText(manuscript, true)
	must(t, e)
	if len(s) != 2 || b[1][0].Text != "放晴" {
		t.Fatal(s, b)
	}
	p, e := a.newStory(Project{Title: "旧稿", Mode: "长篇"}, s, b)
	must(t, e)
	db, e := a.project(p.ID)
	must(t, e)
	_, e = db.Exec("CREATE TABLE secret(x); INSERT INTO secret VALUES('严禁导出')")
	must(t, e)
	data, e := a.archive(p.ID)
	must(t, e)
	if bytes.Contains(data, []byte("严禁导出")) {
		t.Fatal("非作品数据被导出")
	}
	if _, e = a.restore(data[:len(data)-10]); e == nil {
		t.Fatal("损坏仍能还原")
	}
	q, e := a.restore(data)
	must(t, e)
	if q.ID == p.ID || q.Words != 4 {
		t.Fatal(q)
	}
	for _, book := range []Project{p, q} {
		c, e := a.ReadChapter(book.ID, book.LastID)
		must(t, e)
		if c.Blocks[0].Text != "小雨" {
			t.Fatal(c)
		}
	}
}
