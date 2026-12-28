package models_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/models"
)

func TestUsageReconciliation(t *testing.T) {
	root := t.TempDir()
	a, e := desktop.Open(root)
	testutil.Must(t, e)
	defer func() {
		if a != nil {
			desktop.Close(a)
		}
	}()
	testutil.Must(t, models.InitModels(a.Models))
	unknown, known := store.NewID(), store.NewID()
	p := models.Provider{Name: "测试", Currency: "CNY"}
	testutil.Must(t, models.Reserve(a.Models, unknown, "书", "续写", p, 10, 20))
	testutil.Must(t, models.Settle(a.Models, unknown, p, 0, 0))
	rate := 100000.0
	p.Input, p.Output = &rate, &rate
	testutil.Must(t, a.SetBudget("CNY", 1, true))
	if models.Reserve(a.Models, known, "书", "改写", p, 1, 1) == nil {
		t.Fatal("未知费用未阻断硬预算")
	}
	for _, bad := range []struct {
		cur    string
		amount float64
	}{{"USD", 0}, {"CNY", -1}, {"CNY", 1e10}} {
		if a.ReconcileUsage(unknown, bad.cur, bad.amount) == nil {
			t.Fatal("接受错误币种或金额")
		}
	}
	testutil.Must(t, a.ReconcileUsage(unknown, "CNY", 0))
	if a.ReconcileUsage(unknown, "CNY", 1) == nil {
		t.Fatal("覆盖了已核对金额")
	}
	testutil.Must(t, models.Reserve(a.Models, known, "书", "改写", p, 1, 1))
	if a.ReconcileUsage(known, "CNY", 0) == nil {
		t.Fatal("仍在预留时允许核对")
	}
	testutil.Must(t, models.Settle(a.Models, known, p, 2, 1))
	testutil.Must(t, a.ReconcileUsage(known, "CNY", 0.9))
	desktop.Close(a)
	a, e = desktop.Open(root)
	testutil.Must(t, e)
	account, e := a.QueryUsage()
	testutil.Must(t, e)
	if len(account.Rows) != 2 || account.Rows[0].Status != "已回执" || account.Rows[0].Cost == nil || *account.Rows[0].Cost != 0.3 || account.Rows[1].Status != "待核对" || account.Rows[1].Cost != nil {
		t.Fatal("原始费用或回执丢失", account.Rows)
	}
	for i, want := range []float64{0.9, 0} {
		row := account.Rows[i]
		if row.Paid == nil || *row.Paid != want || row.Checked == "" {
			t.Fatal("核对结果未保存", row)
		}
	}
	if models.Reserve(a.Models, store.NewID(), "书", "改写", p, 1, 1) == nil {
		t.Fatal("硬预算仍按估价扣减")
	}
}

func TestModelAdoptionRights(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	p, e := a.CreateProject(creation.Project{Title: "测试", Mode: "长篇"})
	testutil.Must(t, e)
	db, e := library.LibraryDB(a.Library, p.ID)
	testutil.Must(t, e)
	_, e = a.Store.Project(p.ID)
	testutil.Must(t, e)
	_, e = db.Exec(`INSERT INTO catalog_entries(id) VALUES('book');
 INSERT INTO sources(id,entry_id) VALUES('s','book');
 INSERT INTO grants(source_id,revision,rights) VALUES('s','v1','{"local":true,"expires":"","destination":"dest","export":false}');
 INSERT INTO notes VALUES('n','素材','内容','证据'); INSERT INTO note_sources VALUES('n','s')`)
	testutil.Must(t, e)
	apply := func(task string) error {
		c, e := creation.LoadChapter(a.Creation, p.ID, p.LastID)
		testutil.Must(t, e)
		r := ai.AIRun{ID: store.NewID(), Destination: "dest", Status: "completed", Text: "分支", Request: models.AIRequest{ProjectID: p.ID, ChapterID: p.LastID, Task: task, Refs: []string{"n"}}}
		b, _ := json.Marshal(r)
		_, e = db.Exec("INSERT INTO ai_runs(id,data) VALUES(?,?)", r.ID, string(b))
		testutil.Must(t, e)
		_, e = a.ApplyChange(p.ID, r.ID, c.Version, []int{0}, store.NewID())
		return e
	}
	for _, task := range []string{"续写", "剧情推演"} {
		if apply(task) == nil {
			t.Error("禁止导出的来源不应采纳", task)
		}
	}
	_, e = db.Exec("UPDATE grants SET rights=json_set(rights,'$.export',1)")
	testutil.Must(t, e)
	testutil.Must(t, apply("剧情推演"))
	testutil.Must(t, apply("续写"))
	testutil.Must(t, testutil.RevokeForTest(a, p.ID, "s", "v1"))
	for _, task := range []string{"续写", "剧情推演"} {
		if apply(task) == nil {
			t.Error("撤权后不应采纳", task)
		}
	}
	c, e := creation.LoadChapter(a.Creation, p.ID, p.LastID)
	testutil.Must(t, e)
	if c.Outline != "【待审推演】分支" || len(c.Blocks) != 2 {
		t.Fatal(c)
	}
}

func TestModelPreflight(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("越权发送") }))
	defer s.Close()
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	b, e := a.CreateProject(creation.Project{Title: "雾港", Mode: "长篇"})
	testutil.Must(t, e)
	db, e := a.Store.Project(b.ID)
	testutil.Must(t, e)
	p, e := a.SaveProvider(models.Provider{Channel: "local", Name: "本地", URL: s.URL, Model: "mock", Currency: "CNY", Enabled: true}, "")
	testutil.Must(t, e)
	r := ai.AIRun{ID: store.NewID(), Request: models.AIRequest{ProjectID: b.ID, ChapterID: b.LastID, Observer: "作者", ProviderID: p.ID, Task: "构思", Text: "无权限", Limit: 64, Refs: []string{"已撤回"}}}
	testutil.Must(t, models.Reserve(a.Models, r.ID, b.ID, r.Request.Task, p, 64, 64))
	ai.Generate(a.AI, context.Background(), db, r, p, "", "已撤回")
	u, e := a.QueryUsage()
	testutil.Must(t, e)
	if len(u.Rows) > 0 {
		t.Fatal("未出站仍占用预算")
	}
}

func TestTaskAssignment(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	provider, e := a.SaveProvider(models.Provider{Channel: "local", URL: "http://127.0.0.1:18521/v1", Model: "heartpen-qwen", Enabled: true, Currency: "CNY"}, "")
	testutil.Must(t, e)
	v, e := a.PreviewContext(models.AIRequest{ProjectID: p, ChapterID: c[0], ProviderID: provider.ID, Observer: "作者", Task: "构思", Text: "开篇", Limit: 128})
	testutil.Must(t, e)
	testutil.Must(t, a.SetTaskModel("构思", provider.ID))
	if _, e = a.StartRun(v.ID, v.Token, store.NewID()); e == nil || !strings.Contains(e.Error(), "PREVIEW_EXPIRED") {
		t.Fatal("变更分配后未拒绝旧预览", e)
	}
	tasks, e := a.TaskModels()
	testutil.Must(t, e)
	if tasks["构思"] != provider.ID {
		t.Fatal(tasks)
	}
	testutil.Must(t, a.DisableProvider(provider.ID, true))
	if a.SetTaskModel("续写", provider.ID) == nil {
		t.Error("允许分配已禁用的模型")
	}
}

func TestModelReviewMulti(t *testing.T) {
	r := ai.AIRun{Status: "completed", Text: "甲\n乙", Request: models.AIRequest{Task: "改写", Selection: &models.AISelection{First: "a", Last: "b", From: 1, To: 2, Text: "改\n这里"}}}
	c := creation.Chapter{Blocks: []store.Block{{ID: "a", Text: "未改"}, {ID: "b", Text: "这里。"}}}
	got, e := ai.CandidateBlocks(r, c, []int{1})
	testutil.Must(t, e)
	if got[0].Text != "未改" || got[1].Text != "乙。" {
		t.Fatal(got)
	}
	c.Blocks[1].Text = "手动修改"
	if _, e = ai.CandidateBlocks(r, c, []int{1}); e == nil {
		t.Fatal("不应覆盖生成期间的手改")
	}
}

func TestModelRun(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"潮声"}}]}`+"\n\n")
		if strings.Contains(string(b), "停止测试") {
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-stop:
			case <-time.After(4 * time.Second):
			}
			return
		}
		io.WriteString(w, `data: {"usage":{"prompt_tokens":10,"completion_tokens":2}}`+"\n\ndata: [DONE]\n\n")
	}))
	defer s.Close()
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	b, e := a.CreateProject(creation.Project{Title: "雾港", Mode: "长篇"})
	testutil.Must(t, e)
	ch, e := creation.LoadChapter(a.Creation, b.ID, b.LastID)
	testutil.Must(t, e)
	ch, e = creation.SaveChapter(a.Creation, b.ID, b.LastID, ch.Version, []store.Block{{ID: store.NewID(), Text: "听🌊了"}}, store.NewID(), "")
	testutil.Must(t, e)
	p, e := a.SaveProvider(models.Provider{Channel: "local", Name: "本地", URL: s.URL, Model: "mock", Currency: "CNY", Enabled: true}, "")
	testutil.Must(t, e)
	q := models.AIRequest{ProjectID: b.ID, ChapterID: b.LastID, Version: ch.Version, Task: "润色", ProviderID: p.ID, Limit: 64, Observer: "作者", Selection: &models.AISelection{First: ch.Blocks[0].ID, Last: ch.Blocks[0].ID, From: 1, To: 3, Text: "🌊"}}
	v, e := a.PreviewContext(q)
	testutil.Must(t, e)
	if !strings.Contains(v.Prompt, "🌊") || strings.Contains(v.Prompt, "听🌊了") {
		t.Fatal("越过选区")
	}
	testutil.Must(t, a.SetBudget("CNY", 1, true))
	if _, e = a.StartRun(v.ID, v.Token, store.NewID()); e == nil {
		t.Fatal("未知价格不应放行")
	}
	one := 1.0
	p.Input = &one
	p.Output = &one
	p, e = a.SaveProvider(p, "")
	testutil.Must(t, e)
	if _, e = a.StartRun(v.ID, v.Token, store.NewID()); e == nil {
		t.Fatal("预览应失效")
	}
	v, e = a.PreviewContext(q)
	testutil.Must(t, e)
	op := store.NewID()
	id, e := a.StartRun(v.ID, v.Token, op)
	testutil.Must(t, e)
	dup, e := a.StartRun(v.ID, v.Token, op)
	testutil.Must(t, e)
	if id != dup {
		t.Fatal("重复生成")
	}
	await := func(id string, partial bool) ai.AIRun {
		for i := 0; i < 200; i++ {
			r, e := a.GetRun(b.ID, id)
			testutil.Must(t, e)
			if r.Status != "running" || partial && r.Text != "" {
				return r
			}
			time.Sleep(time.Millisecond * 10)
		}
		t.Fatal("超时")
		return ai.AIRun{}
	}
	r := await(id, false)
	if r.Status != "completed" || r.Text != "潮声" {
		t.Fatalf("%+v", r)
	}
	u, e := a.QueryUsage()
	testutil.Must(t, e)
	if len(u.Rows) != 1 || u.Rows[0].Cost == nil || *u.Rows[0].Cost != 0.000012 {
		t.Fatalf("%+v", u)
	}
	got, e := a.ApplyChange(b.ID, id, ch.Version, []int{0}, store.NewID())
	testutil.Must(t, e)
	if got.Blocks[0].Text != "听潮声了" {
		t.Fatal(got)
	}
	got, e = a.UndoChange(b.ID, id, store.NewID())
	testutil.Must(t, e)
	if got.Blocks[0].Text != "听🌊了" {
		t.Fatal(got)
	}
	q.Version = got.Version
	q.Text = "停止测试"
	v, e = a.PreviewContext(q)
	testutil.Must(t, e)
	id, e = a.StartRun(v.ID, v.Token, store.NewID())
	testutil.Must(t, e)
	if r = await(id, true); r.Status != "running" {
		t.Fatalf("%+v", r)
	}
	testutil.Must(t, a.CancelRun(b.ID, id))
	if r = await(id, false); r.Status != "cancelled" || r.Text != "潮声" {
		t.Fatalf("%+v", r)
	}
	if _, e = a.ApplyChange(b.ID, id, got.Version, []int{0}, store.NewID()); e == nil {
		t.Fatal("不应采纳未完成稿")
	}
	testutil.Must(t, a.DisableProvider(p.ID, true))
	if _, e = a.PreviewContext(q); e == nil {
		t.Fatal("禁用仍可发送")
	}
}

func TestModelCredential(t *testing.T) {
	p := models.Provider{ID: store.NewID(), URL: "https://example.com/v1"}
	key := "mock-no-value"
	testutil.Must(t, models.WriteModelSecret(p, key))
	defer models.DeleteModelSecret(p)
	got, e := models.ReadModelSecret(p)
	testutil.Must(t, e)
	if got != key {
		t.Fatal("凭据不匹配")
	}
	p.URL = "https://another.example/v1"
	if _, e = models.ReadModelSecret(p); e == nil {
		t.Fatal("凭据未绑定目的地")
	}
	out, _ := json.Marshal(p)
	if strings.Contains(string(out), key) {
		t.Fatal("明文泄露")
	}
}
