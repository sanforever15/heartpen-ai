package library_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/models"
	"heartpen-ai/python"
)

func TestReviewRestart(t *testing.T) {
	root := t.TempDir()
	a, err := desktop.Open(root)
	testutil.Must(t, err)
	defer func() {
		if a != nil {
			desktop.Close(a)
		}
	}()
	p, err := a.CreateProject(creation.Project{Title: "重开核对", Mode: "长篇"})
	testutil.Must(t, err)
	id, err := a.SaveBookmark(p.ID, library.CatalogEntry{Title: "江南"})
	testutil.Must(t, err)
	g := library.SourceGrant{Holder: "作者", Basis: "自有", Local: true}
	src, err := a.AttachSource(p.ID, id, "原稿", "第一章 渡口\n他走进渡口。\n第二章 归舟\n她走进船舱。\n第三章 空章", g)
	testutil.Must(t, err)
	wait := func(job string) library.AnalysisRun {
		for range 500 {
			r, e := a.GetAnalysisRun(p.ID, job)
			testutil.Must(t, e)
			if r.Status == "completed" {
				return r
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("分析超时")
		return library.AnalysisRun{}
	}
	job, err := a.StartAnalysis(p.ID, src, -1, "人物入场", false)
	testutil.Must(t, err)
	wait(job)
	draft := library.ReviewProgress{Chapter: 1, Filter: "已核实", Titles: map[int]string{1: "归客"}, Reviewed: []int{0, 1}}
	token, err := a.SaveReview(p.ID, job, "", draft)
	testutil.Must(t, err)
	if _, err = a.SaveReview(p.ID, job, "", draft); err == nil {
		t.Fatal("覆盖了更新后的进度")
	}
	if _, err = a.SaveReview(p.ID, job, token, library.ReviewProgress{Reviewed: []int{2}}); err == nil {
		t.Fatal("接受了空章核实标记")
	}
	note, err := a.SaveChapterNote(p.ID, job, 0, "登场")
	testutil.Must(t, err)
	desktop.Close(a)
	a, err = desktop.Open(root)
	testutil.Must(t, err)
	_, err = a.OpenProject(p.ID)
	testutil.Must(t, err)
	entry, err := a.GetCatalogEntry(p.ID, id)
	testutil.Must(t, err)
	info := entry.Sources[0].Reviews["人物入场"]
	if info.Token != token || info.Chapter != 1 || info.Updated == "" || info.Saved != 1 || info.Reviewed != 1 || info.Failed == nil || *info.Failed != 1 {
		t.Fatal("重启后进度统计错误", info)
	}
	job, err = a.ResumeReview(p.ID, src, token)
	testutil.Must(t, err)
	r := wait(job)
	d := r.Review
	if d == nil || d.Kind != "人物入场" || d.Chapter != 1 || d.Filter != "已核实" || d.Titles[1] != "归客" || len(d.Reviewed) != 1 || d.Reviewed[0] != 1 || len(d.Saved) != 1 || d.Saved[0] != 0 || d.Titles[0] != "登场" {
		t.Fatalf("恢复进度错误 %+v", d)
	}
	again, err := a.SaveChapterNote(p.ID, job, 0, "登场")
	testutil.Must(t, err)
	if again != note {
		t.Fatal("恢复进度后重复生成素材卡")
	}
	db, err := a.Store.Project(p.ID)
	testutil.Must(t, err)
	_, err = db.Exec("UPDATE sources SET body=json_set(body,'$[1][0]','风吹过船舱。') WHERE id=?", src)
	testutil.Must(t, err)
	job, err = a.ResumeReview(p.ID, src, token)
	testutil.Must(t, err)
	if d = wait(job).Review; d == nil || len(d.Reviewed) != 0 || d.Titles[1] != "归客" || d.Filter != "" {
		t.Fatal("证据变化后应保留标题并取消核实")
	}
	token, err = a.SaveReview(p.ID, job, token, *d)
	testutil.Must(t, err)
	if err = a.DeleteReview(p.ID, src, "旧编号"); err == nil {
		t.Fatal("旧编号删除了新进度")
	}
	testutil.Must(t, a.DeleteReview(p.ID, src, token))
	if _, err = a.ResumeReview(p.ID, src, token); err == nil {
		t.Fatal("恢复了已删除的进度")
	}
	token, err = a.SaveReview(p.ID, job, "", *d)
	testutil.Must(t, err)
	testutil.Must(t, a.UpdateGrant(p.ID, src, entry.Sources[0].Revision, g))
	if _, err = a.ResumeReview(p.ID, src, token); err == nil {
		t.Fatal("授权变更后恢复了旧进度")
	}
}

func TestSourceChapterProse(t *testing.T) {
	a, p, _ := testutil.StoryFixture(t, 1)
	title, err := a.SaveBookmark(p, library.CatalogEntry{Title: "分章测试"})
	testutil.Must(t, err)
	const prose = "第二章的故事还没写完。"
	text := "\ufeff第一章 风起\r\n" + prose + "\n第２章：靠岸\n回来了。"
	_, err = a.AttachSource(p, title, "手稿", text, library.SourceGrant{Holder: "作者", Basis: "自写", Local: true, Training: true})
	testutil.Must(t, err)
	entry, err := a.GetCatalogEntry(p, title)
	testutil.Must(t, err)
	src := entry.Sources[0]
	rows, err := a.PreviewSections(text, true)
	testutil.Must(t, err)
	if len(rows) != 2 || len(src.Chapters) != 2 || rows[0].Title != src.Chapters[0] || rows[1].Title != src.Chapters[1] {
		t.Fatal(rows, src.Chapters)
	}
	info, err := a.PreviewTraining(p, src.ID, src.Revision)
	testutil.Must(t, err)
	if info.Count != 2 || info.Sample != prose {
		t.Fatal(info)
	}
}

func TestMarkdownSourceProse(t *testing.T) {
	a, p, _ := testutil.StoryFixture(t, 1)
	id, err := a.SaveBookmark(p, library.CatalogEntry{Title: "手稿"})
	testutil.Must(t, err)
	const line = "第二章：你真的要走吗？"
	text := "\ufeff# 雾港\r\n\r\n## 第一章\r\n他读出了纸条上的字。\r\n" + line + "\r\n第２章：靠岸\r\n### 三年前\r\n## 尾声\r\nChapter 3: A Song"
	_, err = a.AttachSource(p, id, "原稿", text, library.SourceGrant{Holder: "作者", Basis: "自写", Local: true, Training: true})
	testutil.Must(t, err)
	entry, err := a.GetCatalogEntry(p, id)
	testutil.Must(t, err)
	src := entry.Sources[0]
	rows, err := a.PreviewSections(text, true)
	testutil.Must(t, err)
	info, err := a.PreviewTraining(p, src.ID, src.Revision)
	testutil.Must(t, err)
	if len(rows) != 2 || len(src.Chapters) != 2 || src.Chapters[1] != "尾声" || info.Count != 2 || info.Sample != "他读出了纸条上的字。\n"+line+"\n第２章：靠岸\n### 三年前" {
		t.Fatal(rows, src.Chapters, info)
	}
}

func TestGrantRequiresConfirmation(t *testing.T) {
	a, p, _ := testutil.StoryFixture(t, 1)
	id, err := a.SaveBookmark(p, library.CatalogEntry{Title: "书目"})
	testutil.Must(t, err)
	source, err := a.AttachSource(p, id, "书稿", "第一章 甲\n起航", library.SourceGrant{Holder: "作者", Basis: "自有", Local: true})
	testutil.Must(t, err)
	entry, err := a.GetCatalogEntry(p, id)
	testutil.Must(t, err)
	rev := entry.Sources[0].Revision
	if err = a.RevokeGrant(p, source, rev, ""); err == nil {
		t.Fatal("未确认即撤销授权")
	}
	impact, err := a.PreviewRevokeGrant(p, source, rev)
	testutil.Must(t, err)
	if err = a.RevokeGrant(p, source+"错", rev, impact.Token); err == nil {
		t.Fatal("错误对象仍可执行")
	}
	if err = a.RevokeGrant(p, source, rev, impact.Token); err == nil {
		t.Fatal("错用后仍可执行")
	}
	impact, err = a.PreviewRevokeGrant(p, source, rev)
	testutil.Must(t, err)
	a.Store.Confirmation.Expires = time.Now().Add(-time.Second)
	if err = a.RevokeGrant(p, source, rev, impact.Token); err == nil {
		t.Fatal("过期凭据仍可执行")
	}
	impact, err = a.PreviewRevokeGrant(p, source, rev)
	testutil.Must(t, err)
	db, err := library.LibraryDB(a.Library, p)
	testutil.Must(t, err)
	_, err = db.Exec("INSERT INTO notes(id) VALUES('新增'); INSERT INTO note_sources VALUES('新增',?)", source)
	testutil.Must(t, err)
	if err = a.RevokeGrant(p, source, rev, impact.Token); err == nil {
		t.Fatal("影响数量改变后仍可执行")
	}
	impact, err = a.PreviewRevokeGrant(p, source, rev)
	testutil.Must(t, err)
	if impact.Notes != 1 {
		t.Fatal(impact)
	}
	testutil.Must(t, a.RevokeGrant(p, source, rev, impact.Token))
	if err = a.RevokeGrant(p, source, rev, impact.Token); err == nil {
		t.Fatal("允许重复撤权")
	}
}

func TestCatalogAvailability(t *testing.T) {
	a, p, _ := testutil.StoryFixture(t, 1)
	id, err := a.SaveBookmark(p, library.CatalogEntry{Title: "雾港", Author: "林"})
	testutil.Must(t, err)
	check := func(total, available int) {
		t.Helper()
		list, err := a.SearchCatalog(p, "雾港 林", false)
		testutil.Must(t, err)
		entry, err := a.GetCatalogEntry(p, id)
		testutil.Must(t, err)
		if len(list.Entries) != 1 || len(list.Entries[0].Sources) != 0 {
			t.Fatal(list)
		}
		for _, row := range []library.CatalogEntry{entry, list.Entries[0]} {
			if row.SourceCount != total || row.AvailableCount != available {
				t.Fatalf("关联 %d 可分析 %d，预期 %d/%d", row.SourceCount, row.AvailableCount, total, available)
			}
		}
	}
	check(0, 0)
	grant := library.SourceGrant{Holder: "作者", Basis: "自有", Local: true}
	for _, name := range []string{"初稿", "修订稿"} {
		_, err = a.AttachSource(p, id, name, "第一章 渡口\n风起。", grant)
		testutil.Must(t, err)
	}
	check(2, 2)
	item, err := a.GetCatalogEntry(p, id)
	testutil.Must(t, err)
	first, second := item.Sources[0], item.Sources[1]
	grant.Local = false
	testutil.Must(t, a.UpdateGrant(p, first.ID, first.Revision, grant))
	check(2, 1)
	testutil.Must(t, testutil.RevokeForTest(a, p, second.ID, second.Revision))
	check(1, 0)
}

func TestCatalogBookmarks(t *testing.T) {
	a, p, _ := testutil.StoryFixture(t, 1)
	item := library.CatalogEntry{Title: "雾港", Author: "林", Edition: "页面 123", Origin: "中文维基文库", Star: true}
	id, err := a.SaveBookmark(p, item)
	testutil.Must(t, err)
	source, err := a.AttachSource(p, id, "原稿", "灯塔熄灭。", library.SourceGrant{Holder: "作者", Basis: "自有", Local: true})
	testutil.Must(t, err)
	_, err = a.SaveBookmark(p, library.CatalogEntry{ID: id, Star: false})
	testutil.Must(t, err)
	second := item
	second.Edition = "页面 456"
	if _, err = a.SaveBookmarks(p, []library.CatalogEntry{item, second, {Title: "", Origin: "Open Library"}}); err == nil {
		t.Fatal("接受无效书目")
	}
	list, err := a.SearchCatalog(p, "", false)
	testutil.Must(t, err)
	if len(list.Entries) != 1 || list.Entries[0].Star {
		t.Fatal("失败后留下部分修改", list)
	}
	ids, err := a.SaveBookmarks(p, []library.CatalogEntry{item, second, item})
	testutil.Must(t, err)
	if len(ids) != 3 || ids[0] != id || ids[1] == id || ids[2] != id {
		t.Fatal(ids)
	}
	again, err := a.SaveBookmark(p, second)
	testutil.Must(t, err)
	list, err = a.SearchCatalog(p, "", false)
	testutil.Must(t, err)
	if again != ids[1] || len(list.Entries) != 2 || !list.Entries[0].Star || !list.Entries[1].Star {
		t.Fatal(list)
	}
	entry, err := a.GetCatalogEntry(p, id)
	testutil.Must(t, err)
	if len(entry.Sources) != 1 || entry.Sources[0].ID != source || !entry.Sources[0].Grant.Local {
		t.Fatal("重复收藏丢失了来源或授权", entry)
	}
	if _, err = a.SaveBookmarks(p, make([]library.CatalogEntry, 46)); err == nil {
		t.Fatal("超出批量上限")
	}
}

func TestLibraryRights(t *testing.T) {
	a, err := desktop.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer desktop.Close(a)
	p, err := a.CreateProject(creation.Project{Title: "测试", Mode: "长篇"})
	if err != nil {
		t.Fatal(err)
	}
	b := p.ID
	id, err := a.SaveBookmark(b, library.CatalogEntry{Title: "雾港", Author: "作者", Star: true})
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.SearchCatalog(b, "作者", false)
	if err != nil || len(result.Entries) != 1 || !result.Entries[0].Star {
		t.Fatal(result, err)
	}
	if _, err = a.StartAnalysis(b, id, 0, "节奏", false); err == nil {
		t.Fatal("仅书目不可拆书")
	}
	g := library.SourceGrant{Holder: "作者", Basis: "自有", Local: true, Destination: "http://127.0.0.1:1 · 示例"}
	const body = "第一章 起航\r\n雾散了。船靠了岸。\n第二章 回家\n乘客上岸。"
	if _, err = a.AttachSource(b, id, "资料", body, library.SourceGrant{}); err == nil {
		t.Fatal("未知权限应拒绝")
	}
	s, err := a.AttachSource(b, id, "资料", body, g)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := a.GetCatalogEntry(b, id)
	if err != nil || len(entry.Sources) != 1 || len(entry.Sources[0].Chapters) != 2 {
		t.Fatal(entry, err)
	}
	src := entry.Sources[0]
	run, err := a.StartAnalysis(b, s, 0, "节奏", false)
	if err != nil {
		t.Fatal(err)
	}
	var r library.AnalysisRun
	for range 100 {
		r, err = a.GetAnalysisRun(b, run)
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != "running" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if r.Status != "completed" || !strings.Contains(r.Evidence, "船靠了岸") {
		t.Fatal(r)
	}
	for _, status := range []string{"归档", "回收站"} {
		testutil.Must(t, a.SetProjectStatus(b, status))
		if _, err = a.SaveBookmark(b, library.CatalogEntry{Title: "新书"}); err == nil {
			t.Error(status, "允许新增书目")
		}
		if _, err = a.SaveBookmark(b, library.CatalogEntry{ID: id, Star: false}); err == nil {
			t.Error(status, "允许修改收藏")
		}
		if _, err = a.AttachSource(b, id, "新资料", body, g); err == nil {
			t.Error(status, "允许导入")
		}
		if _, err = a.SaveNote(b, run, "新素材"); err == nil {
			t.Error(status, "允许保存素材卡")
		}
		if err = a.UpdateGrant(b, s, src.Revision, g); err == nil {
			t.Error(status, "允许更新授权")
		}
		current, err := a.GetCatalogEntry(b, id)
		testutil.Must(t, err)
		if err = testutil.RevokeForTest(a, b, s, current.Sources[0].Revision); err == nil {
			t.Error(status, "允许删除授权资料")
		}
		if !current.Star || len(current.Sources) != 1 || current.Sources[0].Revision != src.Revision {
			t.Error(status, "书目或授权被改动")
		}
	}
	testutil.Must(t, a.SetProjectStatus(b, "在写"))
	note, err := a.SaveNote(b, run, "行船节奏")
	if err != nil {
		t.Fatal(err)
	}
	cards, err := a.SearchNotes(b, "船靠")
	if err != nil || len(cards) != 1 || cards[0].ID != note {
		t.Fatal(cards, err)
	}
	db, _ := a.Store.Project(b)
	ids := []string{note}
	if _, err = library.LibraryContext(db, ids, "别处"); err == nil {
		t.Fatal("必须核验目的地")
	}
	before, err := library.LibraryContext(db, ids, g.Destination)
	if err != nil || !strings.Contains(before, "船靠") {
		t.Fatal(before, err)
	}
	if err = a.UpdateGrant(b, s, src.Revision, g); err != nil {
		t.Fatal(err)
	}
	after, err := library.LibraryContext(db, ids, g.Destination)
	if err != nil || before == after {
		t.Fatal("更新授权后必须重做预览", err)
	}
	if _, err = a.SaveNote(b, run, "旧结果"); err == nil {
		t.Fatal("过期结果不可入库")
	}
	if err = testutil.RevokeForTest(a, b, s, src.Revision); err == nil {
		t.Fatal("旧修订不能撤销新授权")
	}
	provider, err := a.SaveProvider(models.Provider{Channel: "local", Name: "测试", URL: "http://127.0.0.1:1", Model: "示例", Currency: "CNY", Enabled: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := creation.LoadChapter(a.Creation, b, p.LastID)
	if err != nil {
		t.Fatal(err)
	}
	q := models.AIRequest{ProjectID: b, ChapterID: p.LastID, Version: c.Version, Task: "构思", Text: "构思", Observer: "作者", ProviderID: provider.ID, Limit: 64, Refs: ids}
	v, err := a.PreviewContext(q)
	if err != nil || !strings.Contains(v.Prompt, "船靠") {
		t.Fatal(v, err)
	}
	entry, err = a.GetCatalogEntry(b, id)
	if err != nil {
		t.Fatal(err)
	}
	if err = testutil.RevokeForTest(a, b, s, entry.Sources[0].Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = library.LibraryContext(db, ids, g.Destination); err == nil {
		t.Fatal("旧预览未失效")
	}
	if _, ok := a.Models.Jobs.Previews[v.ID]; ok {
		t.Error("撤权后旧预览仍在缓存中")
	}
	if _, err = a.StartRun(v.ID, v.Token, store.NewID()); err == nil {
		t.Fatal("撤权后旧预览不可提交")
	}
	q.Refs = nil
	if _, err = a.PreviewContext(q); err != nil {
		t.Fatal(err)
	}
	if cards, err = a.SearchNotes(b, ""); err != nil || len(cards) > 0 {
		t.Fatal(cards, err)
	}
	if _, err = a.StartAnalysis(b, s, 0, "节奏", false); err == nil {
		t.Fatal("撤销后不可重新拆书")
	}
}

func TestCatalogLifecycle(t *testing.T) {
	a, p, _ := testutil.StoryFixture(t, 1)
	id, err := a.BeginCatalog(p, "雾港")
	testutil.Must(t, err)
	next, err := a.BeginCatalog(p, "渡船")
	testutil.Must(t, err)
	if _, err = a.CatalogSource(id, "Open Library"); err == nil {
		t.Fatal("已替换的请求仍能联网")
	}
	a.CancelCatalog(id)
	if _, err = a.CatalogSource(next, "任意网址"); err == nil {
		t.Fatal("允许未登记来源")
	}
	testutil.Must(t, a.SavePreferences(store.Preferences{Offline: true, FontSize: 17, LineHeight: 2}))
	if _, err = a.BeginCatalog(p, "旧港"); err == nil {
		t.Fatal("离线时开始联网")
	}
	testutil.Must(t, a.SavePreferences(store.Preferences{FontSize: 17, LineHeight: 2}))
	if _, err = a.CatalogSource(next, "Apple Books"); err == nil {
		t.Fatal("离线前的请求复活")
	}
}

func TestLibraryCancellation(t *testing.T) {
	a, err := desktop.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer desktop.Close(a)
	p, err := a.CreateProject(creation.Project{Title: "书一", Mode: "长篇"})
	if err != nil {
		t.Fatal(err)
	}
	book := p.ID
	if err = a.SavePreferences(store.Preferences{Offline: true, FontSize: 17, LineHeight: 2}); err != nil {
		t.Fatal(err)
	}
	id, err := a.SaveBookmark(book, library.CatalogEntry{Title: "书目"})
	if err != nil {
		t.Fatal(err)
	}
	g := library.SourceGrant{Holder: "我", Basis: "自有", Local: true, Expires: "2001-01-01"}
	if _, err := a.RetryCatalog(book, "书目", []string{"中文维基文库"}); err == nil {
		t.Fatal("离线模式允许重试")
	}
	if res, err := a.SearchCatalog(book, "书目", true); err != nil || len(res.Entries) != 1 || res.Warning == "" {
		t.Fatal(res, err)
	}
	if err = a.OpenCatalogSite("起点", "书目"); err == nil {
		t.Fatal("离线模式不能打开站外链接")
	}
	if _, err = a.AttachSource(book, id, "测试", "一段。", g); err == nil {
		t.Fatal("不得导入过期资料")
	}
	g.Expires = ""
	s, err := a.AttachSource(book, id, "测试", "一段。", g)
	if err != nil {
		t.Fatal(err)
	}
	job, err := a.StartAnalysis(book, s, 0, "节奏", true)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.CancelAnalysis(book, job); err != nil {
		t.Fatal(err)
	}
	r, err := a.GetAnalysisRun(book, job)
	if err != nil || r.Status != "cancelled" || r.Evidence != "" {
		t.Fatal(r, err)
	}
	job, err = a.StartAnalysis(book, s, 0, "节奏", true)
	if err != nil {
		t.Fatal(err)
	}
	a.CloseProject()
	if _, err = a.GetAnalysisRun(book, job); err == nil {
		t.Fatal("切书后不得接收结果")
	}
	if _, err = a.SearchCatalog(book, "", false); err == nil {
		t.Fatal("切书后不得访问原书")
	}
}

func TestLibraryWorker(t *testing.T) {
	if _, err := exec.LookPath("python"); err != nil {
		t.Skip("可选的 Python 未安装")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n, err := library.SegmentCount(ctx, "j7", "r18", []string{"雾散了。船靠了岸。", "靠岸！"})
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	cancel()
	if _, err = library.SegmentCount(ctx, "j7", "r18", []string{"甲。"}); err == nil {
		t.Fatal("取消后不能接收结果")
	}
	original := python.LibraryWorker
	defer func() { python.LibraryWorker = original }()
	python.LibraryWorker = `print('{"v":1,"jobId":"j7","sourceRevision":"r18","status":"completed","results":[{"blockId":"1","sentences":["甲。"]}]}extra')`
	if _, err = library.SegmentCount(context.Background(), "j7", "r18", []string{"甲。"}); err == nil {
		t.Error("拒绝 JSON 以外的内容")
	}
	python.LibraryWorker = "import time; time.sleep(30)"
	ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err = library.SegmentCount(ctx, "j7", "r18", []string{"甲。"}); err == nil || ctx.Err() != context.DeadlineExceeded {
		t.Error("子进程需受超时限制")
	}
	t.Setenv("PATH", t.TempDir())
	r := library.AnalysisRun{ID: "j7", Revision: "r18"}
	r.Analyze(context.Background(), []string{"小船靠岸。"}, "节奏", true, "来源")
	if r.Status != "completed" || r.Warning == "" || !strings.Contains(r.Body, "标点 1 处") {
		t.Error("缺少解释器时应保留基础分析", r)
	}
}
