package library_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/models"
)

type catalogTransport func(*http.Request) (*http.Response, error)

func (f catalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCatalogInterrupted(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{{io.EOF, 2}, {io.ErrUnexpectedEOF, 2}, {context.Canceled, 1}, {context.DeadlineExceeded, 1}} {
		calls := 0
		client := &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return nil, tc.err
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"query":{"search":[{"title":"紅樓夢","pageid":7683}]}}`))}, nil
		})}
		entries, err := library.QueryCatalog(context.Background(), client, "中文维基文库", "https://zh.wikisource.org/w/api.php")
		if calls != tc.want || tc.want == 2 && (err != nil || len(entries) != 1) {
			t.Errorf("请求中断 %v，实际请求 %d 次，返回 %v", tc.err, calls, err)
		}
	}
}

func TestCatalogSources(t *testing.T) {
	for _, fail := range []string{"", "openlibrary.org", "itunes.apple.com", "zh.wikisource.org", "both"} {
		client := &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
			key, body := "q", `{"docs":[{"title":"书名","author_name":["甲"],"first_publish_year":1900,"key":"/works/1"}]}`
			if r.URL.Host == "zh.wikisource.org" {
				key, body = "srsearch", `{"query":{"search":[{"title":"紅樓夢","pageid":7683}]}}`
			}
			if r.URL.Host == "itunes.apple.com" {
				key, body = "term", `{"results":[{"trackName":"书名","artistName":"乙","releaseDate":"2020-01-02","trackId":98765}]}`
			}
			if r.URL.Query().Get(key) != "书&名" || r.URL.Query().Has("名") {
				t.Error(r.URL)
			}
			if fail == r.URL.Host || fail == "both" {
				return nil, context.DeadlineExceeded
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		result := library.CatalogResult{Entries: []library.CatalogEntry{{Title: "本地"}}}
		result.SearchOnline(context.Background(), client, "书&名")
		if fail == "zh.wikisource.org" {
			if len(result.Failed) != 1 || result.Failed[0] != "中文维基文库" {
				t.Fatal("未准确记录失败来源", result.Failed)
			}
			retry := library.CatalogResult{}
			retry.SearchOnline(context.Background(), client, "书&名", result.Failed...)
			if len(retry.Entries) != 0 || len(retry.Failed) != 1 {
				t.Fatal("重试重复请求已成功来源", retry)
			}
		}
		openOK, appleOK := fail != "openlibrary.org" && fail != "both", fail != "itunes.apple.com" && fail != "both"
		if result.Entries[0].Title != "本地" || strings.Contains(result.Warning, "Apple Books") == appleOK || strings.Contains(result.Warning, "Open Library") == openOK {
			t.Fatal(fail, result)
		}
		n := 1
		if openOK {
			if result.Entries[n].Author != "甲" {
				t.Fatal(result)
			}
			n++
		}
		if appleOK {
			e := result.Entries[n]
			if e.Origin != "Apple Books" || e.Author != "乙" || !strings.Contains(e.Edition, "98765") {
				t.Fatal(e)
			}
			n++
		}
		if fail != "zh.wikisource.org" && fail != "both" {
			if len(result.Entries) <= n || result.Entries[n].Title != "紅樓夢" || result.Entries[n].Origin != "中文维基文库" {
				t.Fatal(result)
			}
			n++
		}
		if len(result.Entries) != n {
			t.Fatal(result)
		}
	}
}

func TestLibraryModelAndTraining(t *testing.T) {
	var calls atomic.Int32
	pending := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		data, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(data), "船来了") || strings.Contains(string(data), "不发送") {
			t.Error(string(data))
		}
		if n == 2 {
			close(pending)
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
				t.Error("取消未中断请求")
			}
			return
		}
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"节奏舒缓"}}],"usage":{"prompt_tokens":8,"completion_tokens":4}}`+"\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	a, err := desktop.Open(t.TempDir())
	testutil.Must(t, err)
	defer desktop.Close(a)
	project, err := a.CreateProject(creation.Project{Title: "不发送", Mode: "长篇"})
	testutil.Must(t, err)
	book := project.ID
	p, err := a.SaveProvider(models.Provider{Channel: "local", Name: "示例", Model: "mock", URL: server.URL, Currency: "CNY", Enabled: true}, "")
	testutil.Must(t, err)
	entry, err := a.SaveBookmark(book, library.CatalogEntry{Title: "书目", Origin: "Apple Books"})
	testutil.Must(t, err)
	g := library.SourceGrant{Local: true, Holder: "不发送", Basis: "自有", Destination: p.URL + " · " + p.Model}
	source, err := a.AttachSource(book, entry, "不发送", "第一章\n 船来了。\n\n雾散了。\n第二章\n不发送\n第三章", g)
	testutil.Must(t, err)
	revision := func() string {
		item, err := a.GetCatalogEntry(book, entry)
		testutil.Must(t, err)
		if item.Origin != "Apple Books" {
			t.Fatal(item)
		}
		return item.Sources[0].Revision
	}
	rev := revision()
	preview := func() (library.ModelAnalysisPreview, error) {
		return a.PreviewModelAnalysis(book, source, rev, 0, "节奏", p.ID)
	}
	if _, err := preview(); err == nil {
		t.Fatal("旧的素材卡许可不能外发整章")
	}
	if _, err := a.PreviewTraining(book, source, rev); err == nil {
		t.Fatal("未授权训练")
	}
	g.SendChapter = true
	g.Training = true
	g.Destination = "其他通道"
	testutil.Must(t, a.UpdateGrant(book, source, rev, g))
	rev = revision()
	if _, err := preview(); err == nil {
		t.Fatal("禁止更换授权目的地")
	}
	info, err := a.PreviewTraining(book, source, rev)
	testutil.Must(t, err)
	if info.Count != 2 || !strings.Contains(info.Sample, "船来了") {
		t.Fatal(info)
	}
	path := filepath.Join(t.TempDir(), "样本.jsonl")
	if _, err := a.ExportTraining(book, source, rev); err == nil {
		t.Fatal("未获准导出时不应打开保存对话框")
	}
	if _, err := library.WriteTraining(a.Library, book, source, rev, path); err == nil {
		t.Fatal("训练授权不含导出")
	}
	g.Destination = p.URL + " · " + p.Model
	g.Export = true
	testutil.Must(t, a.UpdateGrant(book, source, rev, g))
	rev = revision()
	ok, err := library.WriteTraining(a.Library, book, source, rev, path)
	testutil.Must(t, err)
	data, err := os.ReadFile(path)
	testutil.Must(t, err)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	var record map[string]string
	if !ok || len(lines) != 2 || json.Unmarshal([]byte(lines[0]), &record) != nil || record["text"] != "船来了。\n雾散了。" || len(record) != 1 {
		t.Fatal(string(data))
	}
	if _, err := library.WriteTraining(a.Library, book, source, rev, path); err == nil {
		t.Fatal("不能覆盖已有文件")
	}
	p.Window = 1024
	p, err = a.SaveProvider(p, "")
	testutil.Must(t, err)
	if _, err = preview(); err == nil {
		t.Fatal("超出上下文窗口")
	}
	p.Window = 8192
	p, err = a.SaveProvider(p, "")
	testutil.Must(t, err)
	v, err := preview()
	testutil.Must(t, err)
	if calls.Load() != 0 || !strings.Contains(v.Prompt, "船来了") || strings.Contains(v.Prompt, "不发送") {
		t.Fatal(v)
	}
	if _, err = a.StartModelAnalysis(book, ""); err == nil {
		t.Fatal("无确认凭据")
	}
	testutil.Must(t, a.SetBudget("CNY", 0, true))
	if _, err = a.StartModelAnalysis(book, v.Token); err == nil || !strings.Contains(err.Error(), "BUDGET_LIMIT") {
		t.Fatal(err)
	}
	testutil.Must(t, a.SetBudget("CNY", 0, false))
	v, err = preview()
	testutil.Must(t, err)
	run, err := a.StartModelAnalysis(book, v.Token)
	testutil.Must(t, err)
	if _, err := a.StartModelAnalysis(book, v.Token); err == nil {
		t.Fatal("重复发送")
	}
	a.Models.Jobs.WG.Wait()
	result, err := a.GetAnalysisRun(book, run)
	testutil.Must(t, err)
	if result.Status != "completed" || result.Body != "节奏舒缓" || !strings.Contains(result.Evidence, "船来了") || calls.Load() != 1 {
		t.Fatal(result)
	}
	account, err := a.QueryUsage()
	testutil.Must(t, err)
	if len(account.Rows) != 1 || account.Rows[0].Status != "已回执" {
		t.Fatal(account)
	}
	_, err = a.SaveNote(book, run, "拆书")
	testutil.Must(t, err)
	v, err = preview()
	testutil.Must(t, err)
	second, err := a.StartModelAnalysis(book, v.Token)
	testutil.Must(t, err)
	select {
	case <-pending:
	case <-time.After(3 * time.Second):
		t.Fatal("未发送")
	}
	testutil.Must(t, a.CancelAnalysis(book, second))
	a.Models.Jobs.WG.Wait()
	cancelled, err := a.GetAnalysisRun(book, second)
	testutil.Must(t, err)
	if cancelled.Status != "cancelled" || cancelled.Body != "" {
		t.Fatal(cancelled)
	}
	v, err = preview()
	testutil.Must(t, err)
	testutil.Must(t, testutil.RevokeForTest(a, book, source, rev))
	if _, err = a.StartModelAnalysis(book, v.Token); err == nil {
		t.Fatal("撤权后预览有效")
	}
	if _, err = library.WriteTraining(a.Library, book, source, rev, path+".new"); err == nil {
		t.Fatal("撤权后可导出")
	}
	if _, err = a.SaveNote(book, run, "旧结果"); err == nil {
		t.Fatal("撤权后结果仍可保存")
	}
	if calls.Load() != 2 {
		t.Fatal("重复或越权发送")
	}
}

func TestCatalogOnline(t *testing.T) {
	if os.Getenv("HEARTPEN_TEST_CATALOG") != "1" {
		t.Skip("仅在启用公开书目测试后联网")
	}
	a, p, _ := testutil.StoryFixture(t, 1)
	chinese, err := a.SearchCatalog(p, "红楼梦", true)
	testutil.Must(t, err)
	found := false
	for _, entry := range chinese.Entries {
		if entry.Origin == "中文维基文库" && (entry.Title == "紅樓夢" || entry.Title == "红楼梦") {
			found = true
		}
	}
	if !found {
		t.Error("未获得中文书目", chinese.Warning)
	}
	r, e := a.SearchCatalog(p, "Jane Eyre", true)
	testutil.Must(t, e)
	for _, b := range r.Entries {
		if b.Origin == "Open Library" && strings.Contains(b.Title, "Jane Eyre") {
			return
		}
	}
	t.Fatalf("未获得指定书目 %s", r.Warning)
}
