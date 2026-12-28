package shared_test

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

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
	"heartpen-ai/pages/shared"
)

func TestImportPreviewMatchesBook(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	for _, split := range []bool{true, false} {
		text := "\ufeff序言\r\n第一章 雨夜\r\n风🌧\n## 尾声\nChapter 3\n完"
		before, e := a.PreviewSections(text, split)
		testutil.Must(t, e)
		if split && (len(before) != 4 || before[1].Words != 2 || before[2].Words != 0) || !split && len(before) != 1 {
			t.Fatal(before)
		}
		p, e := a.CommitImport(creation.Project{Title: "旧稿", Mode: "长篇"}, text, split)
		testutil.Must(t, e)
		after, e := a.ListSections(p.ID)
		testutil.Must(t, e)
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
	a, p, c := testutil.StoryFixture(t, 1)
	ch := testutil.MemoryFinal(t, a, p, c[0], "山雨")
	testutil.Must(t, a.SaveSummary(p, memory.StorySummary{Chapter: c[0], Revision: ch.RevisionID, Observer: "读者", Text: "门外有人"}))
	current, e := shared.BuildArchive(a.Shared, p)
	testutil.Must(t, e)
	extended, _, e := shared.ExtendedArchive(a.Shared, p)
	testutil.Must(t, e)
	old := bytes.Replace(current[65:], []byte(`"Format":2`), []byte(`"Format":1`), 1)
	legacy := append([]byte(fmt.Sprintf("%x\n", sha256.Sum256(old))), old...)
	for i, data := range [][]byte{current, extended, legacy} {
		book, e := shared.Restore(a.Shared, data)
		testutil.Must(t, e)
		s, e := a.GetSummary(book.ID, c[0], "读者")
		testutil.Must(t, e)
		if i == 2 && (!s.Stale || s.Text != "") || i != 2 && (s.Stale || s.Text != "门外有人") {
			t.Fatal(i, s)
		}
	}
}

func TestArchiveExportGuard(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	p, e := a.CreateProject(creation.Project{Title: "雨", Mode: "长篇"})
	testutil.Must(t, e)
	testutil.Must(t, models.InitModels(a.Models))
	path := filepath.Join(t.TempDir(), "演练.heartpen")
	_, finish := models.ModelContext(a.Models, store.NewID(), time.Minute)
	_, e = shared.WriteExtendedBackup(a.Shared, p.ID, path, library.LibraryToday())
	finish()
	if e == nil || !strings.Contains(e.Error(), "模型") {
		t.Error("运行期间未阻止备份", e)
	}
	if _, e = shared.WriteExtendedBackup(a.Shared, p.ID, path, "2000-01-01"); e == nil || !strings.Contains(e.Error(), "日期") {
		t.Error("试恢复跨日未阻止写盘", e)
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("拒绝备份时仍写入文件", e)
	}
	_, e = shared.WriteExtendedBackup(a.Shared, p.ID, path, library.LibraryToday())
	testutil.Must(t, e)
}

func TestArchiveExtended(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	p, e := a.CreateProject(creation.Project{Title: strings.Repeat("雾", 170), Mode: "长篇"})
	testutil.Must(t, e)
	entry, e := a.SaveBookmark(p.ID, library.CatalogEntry{Title: "札记", Author: "作者"})
	testutil.Must(t, e)
	g := library.SourceGrant{Holder: "作者", Basis: "原创", Local: true, Export: true, Training: true, Destination: "旧接收方"}
	s, e := a.AttachSource(p.ID, entry, "允许", "山雨将至", g)
	testutil.Must(t, e)
	g.Export = false
	hidden, e := a.AttachSource(p.ID, entry, "禁止", "禁止迁移", g)
	testutil.Must(t, e)
	db, e := a.Store.Project(p.ID)
	testutil.Must(t, e)
	_, e = db.Exec("INSERT INTO notes VALUES('ok','摘录','山雨','出处'),('bad','混合','禁止迁移','出处');")
	testutil.Must(t, e)
	_, e = db.Exec("INSERT INTO note_sources VALUES('ok',?),('bad',?),('bad',?)", s, s, hidden)
	testutil.Must(t, e)
	r := ai.AIRun{ID: store.NewID(), Request: models.AIRequest{Thread: store.NewID(), ChapterID: p.LastID, ProjectID: p.ID, Observer: "作者", Task: "构思", Text: "出场"}, Status: "completed", Text: "撑伞", Destination: "旧接收方"}
	for i := 0; i < 2; i++ {
		if i == 1 {
			r.ID = store.NewID()
			r.Request.Refs = []string{"bad"}
			r.Text = "禁止迁移"
		}
		raw, _ := json.Marshal(r)
		_, e = db.Exec("INSERT INTO ai_runs(id,thread,chapter,data) VALUES(?,?,?,?)", r.ID, r.Request.Thread, p.LastID, string(raw))
		testutil.Must(t, e)
	}
	data, report, e := shared.ExtendedArchive(a.Shared, p.ID)
	testutil.Must(t, e)
	if report != "已排除 来源 1、素材卡 1、对话轮次 1" {
		t.Fatal(report)
	}
	z, e := gzip.NewReader(bytes.NewReader(data[65:]))
	testutil.Must(t, e)
	raw, e := io.ReadAll(z)
	testutil.Must(t, e)
	testutil.Must(t, z.Close())
	if bytes.Contains(raw, []byte("禁止迁移")) || bytes.Contains(raw, []byte("旧接收方")) {
		t.Fatal("受限内容或连接信息进入压缩包")
	}
	if _, e = shared.Restore(a.Shared, data[:len(data)-1]); e == nil {
		t.Fatal("损坏的压缩备份不应被接受")
	}
	_, e = shared.VerifyRestore(data)
	testutil.Must(t, e)
	q, e := shared.Restore(a.Shared, data)
	testutil.Must(t, e)
	threads, e := a.ListThreads(q.ID)
	testutil.Must(t, e)
	if len(threads) != 1 || threads[0].Text != "撑伞" || threads[0].Request.ProjectID != q.ID || threads[0].Status == "completed" || threads[0].Destination != "" {
		t.Fatal("对话未作为新作品只读记录恢复", threads)
	}
	book, e := a.GetCatalogEntry(q.ID, entry)
	testutil.Must(t, e)
	if len(book.Sources) != 1 || book.Sources[0].ID != s || book.Sources[0].Available || book.Sources[0].Grant.Destination != "" {
		t.Fatal("授权未隔离", book)
	}
	g.Export = true
	testutil.Must(t, a.UpdateGrant(q.ID, s, book.Sources[0].Revision, g))
	notes, e := a.SearchNotes(q.ID, "")
	testutil.Must(t, e)
	if len(notes) != 1 || notes[0].Body != "山雨" {
		t.Fatal(notes)
	}
}

func TestBackupStoryDamage(t *testing.T) {
	for _, change := range []string{
		"UPDATE story_entries SET body='{'",
		"UPDATE story_entries SET body='{}'",
		"UPDATE story_entries SET stale=9",
		"UPDATE story_entries SET body=json_set(body,'$.kind','地图','$.detail','无效图片') WHERE body->>'kind'='宗门'",
		"UPDATE story_entries SET body=json_set(body,'$.people',json_array('不存在'))",
		"UPDATE story_entries SET body=json_set(body,'$.left','不存在') WHERE json_extract(body,'$.kind')='关系'",
		"UPDATE story_entries SET body=json_set(body,'$.block','不存在') WHERE revision IS NOT NULL",
		"UPDATE story_merges SET body='{'",
		"UPDATE story_merges SET dst='不存在'",
		"UPDATE story_finals SET revision=(SELECT revision FROM story_finals ORDER BY rowid LIMIT 1)",
		"INSERT INTO summaries SELECT chapter,'不存在',revision,body,locked,stale,updated FROM summaries LIMIT 1",
		"UPDATE story_jobs SET state='未知状态'",
		"UPDATE summaries SET locked=2",
	} {
		t.Run(change, func(t *testing.T) {
			a, p, c := testutil.StoryFixture(t, 2)
			ch := testutil.MemoryFinal(t, a, p, c[0], "白衣过江")
			testutil.MemoryFinal(t, a, p, c[1], "小舟")
			src, e := a.SaveCharacter(p, store.StoryEntry{Name: "甲", From: c[0], Block: ch.Blocks[0].ID})
			testutil.Must(t, e)
			dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "乙", From: c[0]})
			testutil.Must(t, e)
			sect, e := a.SaveWorldEntry(p, store.StoryEntry{Kind: "宗门", Name: "星海", From: c[0]})
			testutil.Must(t, e)
			_, e = a.SaveRelation(p, store.StoryEntry{Name: "归属", From: c[0], Left: src.ID, Right: sect.ID})
			testutil.Must(t, e)
			m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
			testutil.Must(t, e)
			testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "", m.Token))
			_, e = shared.BuildArchive(a.Shared, p)
			testutil.Must(t, e)
			db, e := a.Store.Project(p)
			testutil.Must(t, e)
			result, e := db.Exec(change)
			testutil.Must(t, e)
			if n, _ := result.RowsAffected(); n == 0 {
				t.Fatal("未写入损坏样本")
			}
			if data, e := shared.BuildArchive(a.Shared, p); e == nil || len(data) != 0 {
				t.Error("普通备份放过损坏记录")
			}
			path := filepath.Join(t.TempDir(), "损坏.heartpen")
			if _, e = shared.WriteExtendedBackup(a.Shared, p, path, library.LibraryToday()); e == nil {
				t.Error("扩展备份放过损坏记录")
			}
			if _, e = os.Stat(path); !os.IsNotExist(e) {
				t.Error("损坏备份已写盘")
			}
		})
	}
}

func TestBackupMergeTiming(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	src, e := a.SaveCharacter(p, store.StoryEntry{Name: "甲", From: c[0]})
	testutil.Must(t, e)
	dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "乙", From: c[0]})
	testutil.Must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "密令", m.Token))
	db, e := a.Store.Project(p)
	testutil.Must(t, e)
	// 模拟旧版已把合并章移到首次登场前。
	_, e = db.Exec("UPDATE sections SET sort_key=3-sort_key")
	testutil.Must(t, e)
	if _, e = shared.BuildArchive(a.Shared, p); e == nil {
		t.Error("普通备份未拒绝倒置的合并时间")
	}
	data, _, e := shared.ExtendedArchive(a.Shared, p)
	testutil.Must(t, e)
	if _, e = shared.VerifyRestore(data); e == nil {
		t.Error("试恢复未拦截异常合并")
	}
	if _, e = shared.Restore(a.Shared, data); e == nil {
		t.Error("异常的扩展备份仍可正式恢复")
	}
	books, e := a.ListProjects()
	testutil.Must(t, e)
	if len(books) != 1 {
		t.Error("恢复失败仍添加作品")
	}
	u, e := a.PreviewUndoMerge(p, dst.ID)
	testutil.Must(t, e)
	if u.Name != "甲" {
		t.Fatal(u)
	}
	testutil.Must(t, a.UndoMerge(p, dst.ID, u.Token))
	_, e = shared.BuildArchive(a.Shared, p)
	testutil.Must(t, e)
}

func TestBackupMergeEnd(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	src, e := a.SaveCharacter(p, store.StoryEntry{Name: "甲", From: c[0], To: c[2]})
	testutil.Must(t, e)
	dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "乙", From: c[0]})
	testutil.Must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "密令", m.Token))
	db, e := a.Store.Project(p)
	testutil.Must(t, e)
	_, e = db.Exec("UPDATE sections SET sort_key=5-sort_key WHERE sort_key IN(2,3)")
	testutil.Must(t, e)
	if _, e = shared.BuildArchive(a.Shared, p); e == nil {
		t.Error("普通备份未拦截过期合并")
	}
	data, _, e := shared.ExtendedArchive(a.Shared, p)
	testutil.Must(t, e)
	if _, e = shared.VerifyRestore(data); e == nil {
		t.Error("扩展试恢复未拦截过期合并")
	}
	if _, e = shared.Restore(a.Shared, data); e == nil {
		t.Error("过期合并仍可恢复")
	}
	books, e := a.ListProjects()
	testutil.Must(t, e)
	if len(books) != 1 {
		t.Error("恢复失败仍添加作品")
	}
	_, e = a.MoveSection(p, c[1], -1)
	testutil.Must(t, e)
	_, e = shared.BuildArchive(a.Shared, p)
	testutil.Must(t, e)
}

func TestExtendedRecordDamage(t *testing.T) {
	for _, change := range []string{"UPDATE sources SET body='[]'", "UPDATE catalog_entries SET title=''", "UPDATE grants SET rights=json_set(rights,'$.holder','')", "UPDATE ai_runs SET chapter='不存在'"} {
		t.Run(change, func(t *testing.T) {
			a, p, c := testutil.StoryFixture(t, 1)
			entry, e := a.SaveBookmark(p, library.CatalogEntry{Title: "札记"})
			testutil.Must(t, e)
			_, e = a.AttachSource(p, entry, "原稿", "雨落", library.SourceGrant{Holder: "作者", Basis: "自有", Local: true, Export: true})
			testutil.Must(t, e)
			db, e := a.Store.Project(p)
			testutil.Must(t, e)
			run := ai.AIRun{ID: store.NewID(), Request: models.AIRequest{ProjectID: p, ChapterID: c[0], Thread: store.NewID(), Observer: "作者", Task: "构思"}, Status: "completed", Text: "山雨"}
			raw, e := json.Marshal(run)
			testutil.Must(t, e)
			_, e = db.Exec("INSERT INTO ai_runs(id,thread,chapter,data) VALUES(?,?,?,?)", run.ID, run.Request.Thread, c[0], string(raw))
			testutil.Must(t, e)
			_, err := db.Exec(change)
			testutil.Must(t, err)
			data, _, err := shared.ExtendedArchive(a.Shared, p)
			testutil.Must(t, err)
			_, err = shared.VerifyRestore(data)
			if err == nil {
				t.Error("损坏的扩展记录通过试恢复")
			}
		})
	}
}

func TestBackupInvalidRevision(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	path := filepath.Join(t.TempDir(), "失败.heartpen")
	for _, raw := range []string{"[]", `[{"id":"x"}]`} {
		_, err = db.Exec("INSERT OR REPLACE INTO revisions VALUES('bad',?,1,'手动保存',?,?)", c[0], raw, store.NowText())
		testutil.Must(t, err)
		if _, err = a.CompareRevisions(p, c[0], "bad"); err == nil {
			t.Error("损坏修订仍能读取")
		}
		if data, err := shared.BuildArchive(a.Shared, p); err == nil || len(data) > 0 {
			t.Error("普通备份没有拦截坏修订")
		}
		if _, err = shared.WriteExtendedBackup(a.Shared, p, path, library.LibraryToday()); err == nil {
			t.Error("扩展备份没有拦截坏修订")
		}
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("试恢复失败仍创建文件")
		}
		books, err := a.ListProjects()
		testutil.Must(t, err)
		if len(books) != 1 || books[0].ID != p || books[0].Status != "在写" {
			t.Fatal("试恢复影响原书架")
		}
	}
}

func TestStoryRoundTrip(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 5)
	_, err := a.SaveMap(p, store.StoryEntry{Name: "河口", From: c[0], Detail: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="})
	testutil.Must(t, err)
	provider, e := a.SaveProvider(models.Provider{Channel: "local", Model: "heartpen-qwen", URL: "http://127.0.0.1:18521/v1", Enabled: true, Currency: "CNY"}, "")
	testutil.Must(t, e)
	entry, e := a.SaveBookmark(p, library.CatalogEntry{Title: "渡口札记"})
	testutil.Must(t, e)
	_, e = a.AttachSource(p, entry, "原稿", "渡口旧闻", library.SourceGrant{Holder: "作者", Basis: "自有", Local: true, Export: true})
	testutil.Must(t, e)
	draft, e := a.SaveDraft(p, c[0], 0, []store.Block{{ID: "river", Text: "城南有桥"}}, store.NewID())
	testutil.Must(t, e)
	_, e = a.SaveWorldEntry(p, store.StoryEntry{Kind: "地点", Name: "南桥", From: c[0], Read: c[0], Block: "river"})
	testutil.Must(t, e)
	src, e := a.SaveCharacter(p, store.StoryEntry{Name: "夜行者", From: c[0], Read: c[4]})
	testutil.Must(t, e)
	dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "渡客", From: c[0], Read: c[0]})
	testutil.Must(t, e)
	sect, e := a.SaveWorldEntry(p, store.StoryEntry{Kind: "宗门", Name: "星海", From: c[0]})
	testutil.Must(t, e)
	link, e := a.SaveRelation(p, store.StoryEntry{Name: "归属", Left: src.ID, Right: sect.ID, From: c[0]})
	testutil.Must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "夜行者", "密令", m.Token))
	f := testutil.MemoryFinal(t, a, p, c[1], "有人过河")
	testutil.Must(t, a.SaveSummary(p, memory.StorySummary{Chapter: c[1], Revision: f.RevisionID, Observer: "读者", Text: "桥上有灯"}))
	q := models.AIRequest{ProjectID: p, ChapterID: c[2], Task: "构思", Text: "下一幕", Observer: "读者", ProviderID: provider.ID, Limit: 256}
	draft, e = a.CreateRevision(p, c[0], draft.Version, draft.Blocks, store.NewID())
	testutil.Must(t, e)
	preview, e := a.PreviewContext(q)
	testutil.Must(t, e)
	if !strings.Contains(preview.Prompt, "桥上有灯") {
		t.Fatal("正文未变时不应停用摘要")
	}
	_, e = a.SaveDraft(p, c[0], draft.Version, []store.Block{{ID: "river", Text: "城南无桥"}}, store.NewID())
	testutil.Must(t, e)
	if _, e = a.StartRun(preview.ID, preview.Token, store.NewID()); e == nil || !strings.Contains(e.Error(), "PREVIEW_EXPIRED") {
		t.Fatal("旧预览仍可发送", e)
	}
	_, e = a.MoveSection(p, c[3], -1)
	testutil.Must(t, e)
	plain, e := shared.BuildArchive(a.Shared, p)
	testutil.Must(t, e)
	extended, _, e := shared.ExtendedArchive(a.Shared, p)
	testutil.Must(t, e)
	for i, data := range [][]byte{plain, extended} {
		book, e := shared.Restore(a.Shared, data)
		testutil.Must(t, e)
		if i == 1 {
			item, e := a.GetCatalogEntry(book.ID, entry)
			testutil.Must(t, e)
			if len(item.Sources) != 1 || item.Sources[0].Available {
				t.Fatal("恢复后须重新授权")
			}
		}
		u, e := a.PreviewUndoMerge(book.ID, dst.ID)
		testutil.Must(t, e)
		testutil.Must(t, a.UndoMerge(book.ID, dst.ID, u.Token))
		r, e := a.GetRelation(book.ID, c[2], "作者", link.ID)
		testutil.Must(t, e)
		if r.Left != src.ID {
			t.Fatal("未恢复原归属")
		}
		q.ProjectID = book.ID
		v, e := a.PreviewContext(q)
		testutil.Must(t, e)
		if strings.Contains(v.Prompt, "桥上有灯") || strings.Contains(v.Prompt, "夜行者") || strings.Contains(v.Prompt, "密令") || !strings.Contains(v.Prompt, "渡客") {
			t.Fatal(v.Prompt)
		}
	}
}

func TestArchiveLarge(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过 132 MiB 压缩备份演练")
	}
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	p, e := a.CreateProject(creation.Project{Title: "旧城", Mode: "长篇"})
	testutil.Must(t, e)
	db, e := a.Store.Project(p.ID)
	testutil.Must(t, e)
	text := strings.Repeat("雨", (4<<20)/3)
	body, _, e := store.EncodeBlocks([]store.Block{{ID: store.NewID(), Text: text}})
	testutil.Must(t, e)
	_, e = db.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<33)
	INSERT INTO revisions SELECT 'r'||i,?,i,'手动保存',?,'今天' FROM seq`, p.LastID, body)
	testutil.Must(t, e)
	data, _, e := shared.ExtendedArchive(a.Shared, p.ID)
	testutil.Must(t, e)
	q, e := shared.Restore(a.Shared, data)
	testutil.Must(t, e)
	copyDB, e := a.Store.Project(q.ID)
	testutil.Must(t, e)
	var n int
	testutil.Must(t, copyDB.QueryRow("SELECT count(*) FROM revisions WHERE blocks_json=?", body).Scan(&n))
	if n != 33 {
		t.Fatal("修订数据缺失", n)
	}
}

func TestArchive(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	manuscript := "第一章 甲\r\n小雨\r\n\r\n第二章 乙\r\n放晴"
	s, b, e := creation.SplitText(manuscript, true)
	testutil.Must(t, e)
	if len(s) != 2 || b[1][0].Text != "放晴" {
		t.Fatal(s, b)
	}
	p, e := creation.NewStory(a.Creation, creation.Project{Title: "旧稿", Mode: "长篇"}, s, b)
	testutil.Must(t, e)
	db, e := a.Store.Project(p.ID)
	testutil.Must(t, e)
	_, e = db.Exec("CREATE TABLE secret(x); INSERT INTO secret VALUES('严禁导出')")
	testutil.Must(t, e)
	data, e := shared.BuildArchive(a.Shared, p.ID)
	testutil.Must(t, e)
	if bytes.Contains(data, []byte("严禁导出")) {
		t.Fatal("非作品数据被导出")
	}
	if _, e = shared.Restore(a.Shared, data[:len(data)-10]); e == nil {
		t.Fatal("损坏仍能还原")
	}
	q, e := shared.Restore(a.Shared, data)
	testutil.Must(t, e)
	if q.ID == p.ID || q.Words != 4 {
		t.Fatal(q)
	}
	for _, book := range []creation.Project{p, q} {
		c, e := a.ReadChapter(book.ID, book.LastID)
		testutil.Must(t, e)
		if c.Blocks[0].Text != "小雨" {
			t.Fatal(c)
		}
	}
}
