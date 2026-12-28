package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestImportPreviewMatchesBook(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	for _, split := range []bool{true, false} {
		text := "\ufeff序言\r\n第一章 雨夜\r\n风🌧\n## 尾声\nChapter 3\n完"
		before, e := a.PreviewSections(text, split)
		must(t, e)
		if split && (len(before) != 4 || before[1].Words != 2 || before[2].Words != 0) || !split && len(before) != 1 {
			t.Fatal(before)
		}
		p, e := a.CommitImport(Project{Title: "旧稿", Mode: "长篇"}, text, split)
		must(t, e)
		after, e := a.ListSections(p.ID)
		must(t, e)
		if len(after) != len(before) {
			t.Fatal(after)
		}
		for i, s := range before {
			if s.Title != after[i].Title || s.Words != after[i].Words {
				t.Fatal(s, after[i])
			}
		}
	}
	if _, e = a.PreviewSections("\x00", true); e == nil {
		t.Fatal("错误编码通过预览")
	}
}

func TestArchiveDisclosure(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	ch := memoryFinal(t, a, p, c[0], "山雨")
	must(t, a.SaveSummary(p, StorySummary{Chapter: c[0], Revision: ch.RevisionID, Observer: "读者", Text: "门外有人"}))
	current, e := a.archive(p)
	must(t, e)
	extended, _, e := a.extendedArchive(p)
	must(t, e)
	old := bytes.Replace(current[65:], []byte(`"Format":2`), []byte(`"Format":1`), 1)
	legacy := append([]byte(fmt.Sprintf("%x\n", sha256.Sum256(old))), old...)
	for i, data := range [][]byte{current, extended, legacy} {
		book, e := a.restore(data)
		must(t, e)
		s, e := a.GetSummary(book.ID, c[0], "读者")
		must(t, e)
		if i == 2 && (!s.Stale || s.Text != "") || i != 2 && (s.Stale || s.Text != "门外有人") {
			t.Fatal(i, s)
		}
	}
}

func TestArchiveExportGuard(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	p, e := a.CreateProject(Project{Title: "雨", Mode: "长篇"})
	must(t, e)
	must(t, a.initModels())
	path := filepath.Join(t.TempDir(), "演练.heartpen")
	_, finish := a.modelContext(newID(), time.Minute)
	_, e = a.writeExtendedBackup(p.ID, path, libraryToday())
	finish()
	if e == nil || !strings.Contains(e.Error(), "模型") {
		t.Error("运行期间未阻止备份", e)
	}
	if _, e = a.writeExtendedBackup(p.ID, path, "2000-01-01"); e == nil || !strings.Contains(e.Error(), "日期") {
		t.Error("试恢复跨日未阻止写盘", e)
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("拒绝备份时仍写入文件", e)
	}
	_, e = a.writeExtendedBackup(p.ID, path, libraryToday())
	must(t, e)
}

func TestArchiveExtended(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	p, e := a.CreateProject(Project{Title: strings.Repeat("雾", 170), Mode: "长篇"})
	must(t, e)
	entry, e := a.SaveBookmark(p.ID, CatalogEntry{Title: "札记", Author: "作者"})
	must(t, e)
	g := SourceGrant{Holder: "作者", Basis: "原创", Local: true, Export: true, Training: true, Destination: "旧接收方"}
	s, e := a.AttachSource(p.ID, entry, "允许", "山雨将至", g)
	must(t, e)
	g.Export = false
	hidden, e := a.AttachSource(p.ID, entry, "禁止", "禁止迁移", g)
	must(t, e)
	db, e := a.runDB(p.ID)
	must(t, e)
	_, e = db.Exec("INSERT INTO notes VALUES('ok','摘录','山雨','出处'),('bad','混合','禁止迁移','出处');")
	must(t, e)
	_, e = db.Exec("INSERT INTO note_sources VALUES('ok',?),('bad',?),('bad',?)", s, s, hidden)
	must(t, e)
	r := AIRun{ID: newID(), Request: AIRequest{Thread: newID(), ChapterID: p.LastID, ProjectID: p.ID, Observer: "作者", Task: "构思", Text: "出场"}, Status: "completed", Text: "撑伞", Destination: "旧接收方"}
	for i := 0; i < 2; i++ {
		if i == 1 {
			r.ID = newID()
			r.Request.Refs = []string{"bad"}
			r.Text = "禁止迁移"
		}
		raw, _ := json.Marshal(r)
		_, e = db.Exec("INSERT INTO ai_runs(id,thread,chapter,data) VALUES(?,?,?,?)", r.ID, r.Request.Thread, p.LastID, string(raw))
		must(t, e)
	}
	data, report, e := a.extendedArchive(p.ID)
	must(t, e)
	if report != "已排除 来源 1、素材卡 1、对话轮次 1" {
		t.Fatal(report)
	}
	z, e := gzip.NewReader(bytes.NewReader(data[65:]))
	must(t, e)
	raw, e := io.ReadAll(z)
	must(t, e)
	must(t, z.Close())
	if bytes.Contains(raw, []byte("禁止迁移")) || bytes.Contains(raw, []byte("旧接收方")) {
		t.Fatal("受限内容或连接信息进入压缩包")
	}
	if _, e = a.restore(data[:len(data)-1]); e == nil {
		t.Fatal("损坏的压缩备份不应被接受")
	}
	_, e = verifyRestore(data)
	must(t, e)
	q, e := a.restore(data)
	must(t, e)
	threads, e := a.ListThreads(q.ID)
	must(t, e)
	if len(threads) != 1 || threads[0].Text != "撑伞" || threads[0].Request.ProjectID != q.ID || threads[0].Status == "completed" || threads[0].Destination != "" {
		t.Fatal("对话未作为新作品只读记录恢复", threads)
	}
	book, e := a.GetCatalogEntry(q.ID, entry)
	must(t, e)
	if len(book.Sources) != 1 || book.Sources[0].ID != s || book.Sources[0].Available || book.Sources[0].Grant.Destination != "" {
		t.Fatal("授权未隔离", book)
	}
	g.Export = true
	must(t, a.UpdateGrant(q.ID, s, book.Sources[0].Revision, g))
	notes, e := a.SearchNotes(q.ID, "")
	must(t, e)
	if len(notes) != 1 || notes[0].Body != "山雨" {
		t.Fatal(notes)
	}
}

func TestBackupInvalidRevision(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	db, err := a.project(p)
	must(t, err)
	path := filepath.Join(t.TempDir(), "失败.heartpen")
	for _, raw := range []string{"[]", `[{"id":"x"}]`} {
		_, err = db.Exec("INSERT OR REPLACE INTO revisions VALUES('bad',?,1,'手动保存',?,?)", c[0], raw, nowText())
		must(t, err)
		if _, err = a.CompareRevisions(p, c[0], "bad"); err == nil {
			t.Error("损坏修订仍能读取")
		}
		if data, err := a.archive(p); err == nil || len(data) > 0 {
			t.Error("普通备份没有拦截坏修订")
		}
		if _, err = a.writeExtendedBackup(p, path, libraryToday()); err == nil {
			t.Error("扩展备份没有拦截坏修订")
		}
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("试恢复失败仍创建文件")
		}
		books, err := a.ListProjects()
		must(t, err)
		if len(books) != 1 || books[0].ID != p || books[0].Status != "在写" {
			t.Fatal("试恢复影响原书架")
		}
	}
}

func TestArchiveLarge(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过 132 MiB 压缩备份演练")
	}
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	p, e := a.CreateProject(Project{Title: "旧城", Mode: "长篇"})
	must(t, e)
	db, e := a.project(p.ID)
	must(t, e)
	text := strings.Repeat("雨", (4<<20)/3)
	body, _, e := encodeBlocks([]Block{{newID(), text}})
	must(t, e)
	_, e = db.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<33)
	INSERT INTO revisions SELECT 'r'||i,?,i,'手动保存',?,'今天' FROM seq`, p.LastID, body)
	must(t, e)
	data, _, e := a.extendedArchive(p.ID)
	must(t, e)
	q, e := a.restore(data)
	must(t, e)
	copyDB, e := a.project(q.ID)
	must(t, e)
	var n int
	must(t, copyDB.QueryRow("SELECT count(*) FROM revisions WHERE blocks_json=?", body).Scan(&n))
	if n != 33 {
		t.Fatal("修订数据缺失", n)
	}
}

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
