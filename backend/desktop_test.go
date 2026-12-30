//go:build production && desktop && smoke

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	osruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	com "golang.org/x/sys/windows"
	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
)

func TestDesktop(t *testing.T) {
	osruntime.LockOSThread()
	defer osruntime.UnlockOSThread()
	testutil.Must(t, com.CoInitializeEx(0, com.COINIT_APARTMENTTHREADED))
	defer com.CoUninitialize()
	root := t.TempDir()
	a, e := desktop.Open(root)
	testutil.Must(t, e)
	second := os.Getenv("HEARTPEN_TEST_READER") == "1"
	recovery := os.Getenv("HEARTPEN_TEST_READER") == "2"
	graph := !second && os.Getenv("HEARTPEN_TEST_GRAPH") == "1"
	novel := !second && os.Getenv("HEARTPEN_TEST_NOVEL") != ""
	if graph || novel {
		title := "图谱验收"
		sections := []creation.Section{{Title: "第一章"}}
		text := [][]store.Block{{{ID: store.NewID(), Text: ""}}}
		if novel {
			title = "长篇验收" + os.Getenv("HEARTPEN_TEST_NOVEL")
			sections = make([]creation.Section, 500)
			text = make([][]store.Block, 500)
			for i := range sections {
				sections[i].Title = fmt.Sprintf("第%d章", i+1)
				text[i] = []store.Block{{ID: store.NewID(), Text: strings.Repeat("雾港", 1000)}}
			}
		}
		b, err := creation.NewStory(a.Creation, creation.Project{Title: title, Mode: "长篇"}, sections, text)
		testutil.Must(t, err)
		db, err := library.LibraryDB(a.Library, b.ID)
		testutil.Must(t, err)
		if novel {
			_, err = db.Exec(`INSERT INTO catalog_entries VALUES('b','验收','','','本地',0);
			INSERT INTO sources VALUES('s','b','样本','[]','[]');
			INSERT INTO grants VALUES('s','r','{"local":true,"expires":""}','');
			INSERT INTO notes SELECT id,title,blocks_json,'段落' FROM drafts JOIN sections ON sections.id=drafts.chapter_id;
			INSERT INTO note_sources SELECT id,'s' FROM notes;`)
			testutil.Must(t, err)
		}
		_, err = db.Exec(`WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x<2000)
		INSERT INTO story_entries(id,chapter,body)
		SELECT 'n'||x,?1,json_object('id','n'||x,'name','弟子'||x,'kind','人物','from',?1,'status','已确认') FROM n`, b.LastID)
		testutil.Must(t, err)
		_, err = db.Exec(`WITH RECURSIVE n(x) AS (VALUES(0) UNION ALL SELECT x+1 FROM n WHERE x<9999)
		INSERT INTO story_entries(id,chapter,body)
		SELECT 'e'||x,?1,json_object('id','e'||x,'name','同门'||x,'kind','关系','from',?1,'status','已确认',
		'left','n'||(x%1000+1),'right','n'||(1001+(x+x/1000)%1000),'layer','人际') FROM n`, b.LastID)
		testutil.Must(t, err)
	}
	if second || recovery {
		b, e := a.CreateProject(creation.Project{Title: "双窗口", Mode: "短篇"})
		testutil.Must(t, e)
		_, e = a.SaveDraft(b.ID, b.LastID, 0, []store.Block{{ID: "p", Text: "只读验证"}}, store.NewID())
		testutil.Must(t, e)
		if recovery {
			desktop.Close(a)
			testutil.Must(t, os.WriteFile(filepath.Join(root, "应用.db"), []byte("损坏样本"), 0600))
		} else {
			defer desktop.Close(a)
		}
		a = desktop.OpenDesktop(root)
		if !a.Store.ReadOnly || (a.Store.Recovery != "") != recovery {
			t.Fatal("只读入口错误")
		}
	}
	if novel {
		desktop.Close(a)
		a, e = desktop.Open(root)
		testutil.Must(t, e)
	}
	start := time.Now()
	opts := (&App{a}).window()
	opts.StartHidden = true
	opts.SingleInstanceLock = nil
	opts.Windows = &windows.Options{WebviewUserDataPath: t.TempDir()}
	result := make(chan string, 2)
	opts.OnDomReady = func(ctx context.Context) {
		runtime.EventsOn(ctx, "smoke:editable", func(...any) {
			d := time.Since(start)
			t.Log("打开至可编辑", d)
			if d > 5*time.Second {
				t.Error("超过五秒")
			}
		})
		runtime.EventsOn(ctx, "smoke:result", func(args ...any) {
			msg := args[0].(string)
			if graph && msg == "通过" && len(args) < 2 {
				msg = "缺少图谱性能记录"
			} else if len(args) > 1 {
				t.Log(args[1])
			}
			select {
			case result <- msg:
			default:
			}
			if msg != "通过" {
				runtime.EventsEmit(ctx, "editor:closed")
			} else {
				runtime.Quit(ctx)
			}
		})
		runtime.WindowExecJS(ctx, `(async()=>{
 window.onerror=(msg,file,line,col,error)=>window.runtime.EventsEmit('smoke:result',msg+' '+error?.stack)
 window.onunhandledrejection=e=>window.runtime.EventsEmit('smoke:result',String(e.reason))
 const pause=ms=>new Promise(res=>setTimeout(res,ms))
 const button=label=>Array.from(document.querySelectorAll("button")).find(b=>b.innerText.trim()===label)
 const wait=async (fn,label)=>{for(let i=0;i<80;i++){if(fn())return;await pause(50)}throw Error(label+' '+document.body.innerText.slice(0,300))}
 const click=async label=>{await wait(()=>button(label),label);button(label).click();await pause(100)}
 const input=(el,text)=>{Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el),'value').set.call(el,text);el.dispatchEvent(new Event('input',{bubbles:true}))}
 try{
 if(window.go.main.Reader){
 if(await window.go.main.Reader.RecoveryReason())await wait(()=>button("选择作品目录"),"未显示恢复入口")
 await click("双窗口")
 await click("双窗口")
 if(!button('第一章'))throw Error('只读目录被清空')
 await wait(()=>document.querySelector('article')?.innerText.includes('只读验证'),'只读窗口未显示最新正文')
 if(await window.go.main.Reader.RecoveryReason())await wait(()=>button("导出全书"),"未显示全书导出")
 if(window.go.main.App || document.querySelector('textarea') || window.go.main.Reader.SaveDraft)throw Error('只读窗口暴露编辑能力')
 window.runtime.EventsEmit('smoke:result','通过')
 return
 }
 const sample=(await window.go.main.App.ListProjects())[0]
 if(sample?.title.startsWith("长篇验收")){
 await wait(()=>button("继续写作"),"书架未加载")
 button("继续写作").click()
 const area=()=>document.querySelector('textarea.ed-body')
 await wait(()=>area()?.value.length===2000&&!area().readOnly,"长篇未打开")
 window.runtime.EventsEmit('smoke:editable')
 if(sample.title==='长篇验收cold'){window.runtime.EventsEmit('smoke:result','通过');return}
 const api=window.go.main.App,save=api.SaveDraft,saves=[],changes=[],search=[]
 if(sample.title==='长篇验收selection'){
 const instruction=()=>document.querySelector('[aria-label="对话指令"]')
 const local=await api.SaveProvider({channel:'local',model:'test',enabled:true,currency:'CNY',url:'http://127.0.0.1:18521/v1'},'')
 const excerpt='雾'.repeat(70)+'🚤\n\n夜船抵岸。'
 input(area(),'引子🌧\n'+excerpt+'\n尾声')
 await pause(60)
 const choose=(start,end)=>{
 area().focus()
 area().dispatchEvent(new FocusEvent('focusin',{bubbles:true}))
 area().setSelectionRange(start,end)
 area().dispatchEvent(new MouseEvent('mouseup',{bubbles:true}))
 }
 choose(5,5+excerpt.length)
 await click('润色选区')
 input(instruction(),'保留船名')
 await click('展开 ↗')
 const model=document.querySelector('[aria-label="本轮模型"]')
 await wait(()=>Array.from(model.options).some(o=>o.value===local.id),'模型未加载')
 model.value=local.id
 model.dispatchEvent(new Event('change',{bubbles:true}))
 const preview=api.PreviewContext
 let release
 api.PreviewContext=async q=>{
 const result=await preview(q)
 await new Promise(resolve=>{release=resolve})
 return result
 }
 await click('预览并发送')
 await wait(()=>release,'预览未返回')
 input(instruction(),'改用倒叙')
 release()
 await wait(()=>!button('预览并发送').disabled,'等待预览超时')
 if(button('确认发送')||instruction().value!=='改用倒叙')throw Error('旧预览仍可发送或覆盖了新指令')
 api.PreviewContext=preview
 await click('核对选区')
 const review=document.querySelector('[aria-label="选区原文"]')
 if(!review?.innerText.includes('第 2 至 4 段')||!review.innerText.includes('76 字')||!review.textContent.includes(excerpt))throw Error('长选区核对缺少段落、字数或原文')
 await click('定位到正文')
 await wait(()=>area()&&document.activeElement===area()&&area().value.slice(area().selectionStart,area().selectionEnd)===excerpt,'未定位到原选区')
 await click('预览并发送')
 await wait(()=>button('确认发送'),'无法重新预览')
 const sent=document.querySelector('[aria-label="发送前预览"]').innerText
 if(!sent.includes('改用倒叙')||!sent.includes('夜船抵岸')||sent.includes('尾声'))throw Error('重新预览内容错误')
 await click('取消选区')
 if(button('确认发送')||!button('预览并发送').disabled)throw Error('取消选区后仍可发送')
 window.runtime.EventsEmit('smoke:result','通过')
 return
 }
 api.SaveDraft=async(...args)=>{const start=performance.now();const r=await save(...args);saves.push(performance.now()-start);return r}
 for(let n=1;n<=100;n++){
 input(area(),area().value+'。')
 const target='第'+(n+1)+'章'
 const next=button(target),start=performance.now()
 next.click()
 while(document.querySelector('.ed-title')?.innerText!==target||!area()||area().readOnly){
 if(performance.now()-start>4000)throw Error('切章超时')
 await pause(5)
 }
 changes.push(performance.now()-start)
 const t=performance.now()
 const rows=await api.SearchNotes(sample.id,target)
 search.push(performance.now()-t)
 if(rows.length!==1||rows[0].title!==target)throw Error('未命中指定素材卡')
 }
 if(saves.length!==100)throw Error('未收到全部写入回执')
 const p95=a=>a.sort((a,b)=>a-b)[94]
 const msg='100 次 P95（毫秒）切章含保存 '+p95(changes).toFixed(1)+'，写入回执 '+p95(saves).toFixed(1)+'，素材检索 '+p95(search).toFixed(1)
 if(p95(changes)>300||p95(saves)>500||p95(search)>500)throw Error(msg)
 window.runtime.EventsEmit('smoke:result','通过',msg)
 return
 }
 if(sample?.title==='图谱验收'){
 await click("继续写作")
 await click("知识图谱")
 await wait(()=>document.querySelector('.graph-box'),'图谱未打开')
 const limit=document.querySelector('select[aria-label="图谱每页条数"]')
 if(!limit)throw Error('缺少每页100条选项')
 limit.value='100'
 limit.dispatchEvent(new Event('change',{bubbles:true}))
 const ready=()=>document.querySelectorAll('.graph-box details .btn')
 await wait(()=>ready().length===200,'未展示200个节点')
 const elapsed=[],query=[]
 const api=window.go.main.App,read=api.QueryGraphPage
 api.QueryGraphPage=async(...args)=>{const start=performance.now();const page=await read(...args);query.push(performance.now()-start);return page}
 for(let i=1;i<=20;i++){
 const start=performance.now()
 button('下一页').click()
 while(!document.querySelector('.graph-box')?.textContent.includes('同门'+i*100+' →')){
 if(performance.now()-start>4000)throw Error('图谱翻页超时 '+i)
 await pause(5)
 }
 const nodes=ready()
 if(new Set(Array.from(nodes,b=>b.textContent)).size!==200||!nodes[199].offsetHeight)throw Error('图谱未完成布局')
 elapsed.push(performance.now()-start)
 }
 if(query.length!==20)throw Error('分页请求次数异常 '+query.length)
 const p95=values=>values.sort((a,b)=>a-b)[18]
 const message='20 次翻页，200 节点，查询含桥接 P95 '+p95(query).toFixed(1)+' 毫秒，点击至布局 P95 '+p95(elapsed).toFixed(1)+' 毫秒'
 if(p95(elapsed)>1000)throw Error(message)
 window.runtime.EventsEmit('smoke:result','通过',message)
 return
 }
 await click('导入旧稿')
 const chooseFile=window.go.main.App.PreviewImport
 window.go.main.App.PreviewImport=async()=>'第一章 雨夜\n风🌧\n第二章 晴'
 await click('选择 TXT / Markdown')
 await wait(()=>document.querySelectorAll('[aria-label="分章预览"] li').length===2,'未展示分章结果')
 if(!document.querySelector('[aria-label="分章预览"]').innerText.includes('空章'))throw Error('未提示空章')
 document.querySelector('.modal input[type=checkbox]').click()
 await wait(()=>document.querySelectorAll('[aria-label="分章预览"] li').length===1,'取消分章后没有重新预览')
 window.go.main.App.PreviewImport=chooseFile
 document.querySelector('.modal [aria-label="关闭"]').click()
 await wait(()=>!document.querySelector('.modal'),'预览未关闭')
 await click("新建作品")
 input(document.querySelector(".modal input"),"雾港")
 await click("创建并开始写作")
 const area=()=>document.querySelector('textarea.ed-body')
 const writable=()=>area()&&!area().readOnly
 const chapter=async title=>{
 await wait(()=>button(title)&&writable(),title+' 切换前仍在保存')
 button(title).click()
 await wait(()=>document.querySelector('.ed-title')?.innerText===title&&writable(),title+' 未完成切换')
 }
 await wait(writable,'无写作台')
 const app=window.go.main.App
 const [book]=await app.ListProjects()
 const readSaved=()=>app.ReadChapter(book.id,book.lastId)
 const composition=(phase,data)=>area().dispatchEvent(new CompositionEvent('composition'+phase,{bubbles:true,data}))
 const before=await readSaved()
 composition('start','')
 input(area(),'di')
 area().dispatchEvent(new KeyboardEvent('keydown',{key:'s',ctrlKey:true,isComposing:true,bubbles:true}))
 await pause(1400)
 if((await readSaved()).version!==before.version)throw Error('中文选词期间把未确认拼音写入了草稿')
 if(area().value!=='di')throw Error('组词时文本被重置')
 input(area(),'')
 composition('end','')
 await pause(1200)
 if((await readSaved()).version!==before.version||area().value!=='')throw Error('取消选词仍然保存了草稿')
 composition('start','')
 input(area(),'di')
 input(area(),'第一行🌧\n第二行')
 composition('end','第一')
 await click("大纲与目录")
 if((await readSaved()).blocks.map(b=>b.text).join('\n')!=='第一行🌧\n第二行')throw Error('选词确认后未保存正文')
 await click("新增章节")
 input(document.querySelectorAll(".modal input")[1],"第二章")
 await click("保存")
 await click("章节写作台")
 await wait(area,'无法切章')
 await chapter("第二章")
 if(area().value!=='')throw Error('章节串稿')
 input(area(),'新的段落')
 area().setSelectionRange(1,3)
 const prompt=()=>document.querySelector('textarea[aria-label="对话指令"]')
 input(prompt(),'后章秘密')
 await chapter("第一章")
 if(prompt().value)throw Error('后章指令串稿')
 if(area().value!=='第一行🌧\n第二行')throw Error('原稿丢失')
 await click("保存版本")
 for(let n=0;n<10;n++){
 await chapter("第二章")
 if(area().value!=='新的段落')throw Error('第二章内容丢失')
 if(prompt().value!=='后章秘密')throw Error('指令未恢复')
 await wait(()=>area().selectionStart===1&&area().selectionEnd===3,'选区未恢复')
 await chapter("第一章")
 if(area().value!=='第一行🌧\n第二行')throw Error('快速切章丢稿')
 }
 input(area(),'新序\n第一行🌧\n第二行改')
 await click('历史')
 const oldLines=()=>document.querySelectorAll('main label input[type=checkbox]')
 await wait(()=>oldLines().length===2,'历史稿未显示两段')
 if(!oldLines()[1].closest('label').nextElementSibling.innerText.includes('第 3 段 · 第二行改'))throw Error('版本预览错位')
 oldLines()[1].click()
 await click('恢复1 段')
 await click('生成新修订')
 await wait(()=>!button('生成新修订'),'恢复未完成')
 await click('章节写作台')
 await wait(()=>area()?.value==='新序\n第一行🌧\n第二行','局部恢复覆盖了其他段落')
 await click('定稿')
 await click('确认定稿 · 0 条事实')
 const summary=()=>document.querySelector('textarea[aria-label="前情摘要"]')
 await wait(summary,'无摘要')
 input(summary(),'这是一份人工编辑的摘要')
 const lock=()=>summary().closest('article').querySelector('input[type=checkbox]')
 lock().click()
 await click('确认保存')
 await wait(()=>summary()&&lock().checked&&!button('确认保存').disabled,'摘要未锁定')
 input(summary(),'核对后更新的摘要')
 lock().click()
 await click('确认保存')
 await wait(()=>document.querySelector('[role=dialog]')?.innerText.includes('这是一份人工编辑的摘要'),'未显示原锁定稿')
 await click('返回编辑')
 if(summary().value!=='核对后更新的摘要')throw Error('取消覆盖后丢失编辑')
 await click('确认保存')
 await click('覆盖并解除锁定')
 await wait(()=>summary()&&summary().value==='核对后更新的摘要'&&!button('离线重建').disabled,'未保存解锁稿')
 await click('离线重建')
 await wait(()=>summary()&&summary().value!=='核对后更新的摘要','重建后仍显示旧摘要')
 const entry=await app.SaveBookmark(book.id,{title:'渡口',star:true})
 const grant={holder:'作者',basis:'自有',local:true}
 const source=await app.AttachSource(book.id,entry,'江南原稿','第一章 江畔\n岸边的灯还亮着。风吹过渡口。\n第二章 孤灯\n夜鸟飞过。\n第三章 空章\n第四章 大雨\n夜雨落下。',grant)
 await click('灵感素材库')
 await click('去拆书')
 await wait(()=>button('本地分析'),'无可分析的来源')
 const whole=[...document.querySelectorAll('label')].find(el=>el.textContent.includes('分析整书'))
 whole.querySelector('input').click()
 await click('本地分析')
 await click('下一待核对章')
 const title=()=>document.querySelector('[aria-label="素材卡标题"]')
 if(!title()?.value.includes('孤灯'))throw Error('未定位第二章')
 input(title(),'江畔灯影')
 await click('标为已核实')
 const filter=()=>document.querySelector('[aria-label="核对状态"]')
 filter().value='已核实'
 filter().dispatchEvent(new Event('change',{bubbles:true}))
 await click('我的素材卡')
 await click('拆书分析')
 await wait(()=>button('保存已核实（1）'),'未恢复核实进度')
 if(title()?.value!=='江畔灯影'||filter()?.value!=='已核实')throw Error('未恢复章节、标题或筛选')
 const confirm=window.confirm
 window.confirm=()=>false
 await click('结束本轮核对')
 window.confirm=confirm
 if(title()?.value!=='江畔灯影')throw Error('取消结束后丢失核对进度')
 await click('保存核对进度')
 await wait(()=>button('更新核对进度'),'未保存进度')
 window.confirm=()=>false
 await click('伏笔')
 window.confirm=confirm
 if(title())throw Error('刚保存的核对进度仍被当成未保存')
 await click('本地分析')
 await wait(()=>button('保存核对进度'),'伏笔和节奏共用了进度')
 input(title(),'暗藏的来信')
 await click('标为已核实')
 await click('保存核对进度')
 await wait(()=>button('更新核对进度'),'伏笔进度未保存')
 const reopenReview=async()=>{
   await click('创作中心')
   await click('继续写作')
   await click('灵感素材库')
   await click('去拆书')
   await click('继续上次核对')
 }
 await reopenReview()
 await wait(()=>button('保存已核实（1）'),'重新打开作品后未恢复核实进度')
 if(title()?.value!=='江畔灯影'||filter()?.value!=='已核实')throw Error('重开后章节、标题或筛选丢失')
 await click('保存已核实（1）')
 await wait(()=>button('本章已保存'),'未保存素材卡')
 await click('我的素材卡')
 await click('拆书分析')
 await wait(()=>button('本章已保存')?.disabled,'未恢复保存状态')
 await reopenReview()
 await wait(()=>button('本章已保存')?.disabled,'恢复进度时未同步后续保存的素材卡')
 await app.SaveBookmark(book.id,{title:'空白书目',star:true})
 await app.AttachSource(book.id,entry,'另一份原稿','第一章 旧稿\n雨声。',grant)
 await click('管理书目与授权')
 await wait(()=>document.querySelectorAll('tbody tr').length===2,'书目未加载')
 const statusFilter=document.querySelector('[aria-label="资料状态"]')
 statusFilter.value='有核对进度'
 statusFilter.dispatchEvent(new Event('change',{bubbles:true}))
 await wait(()=>document.querySelectorAll('tbody tr').length===1&&button('核对进度（2）'),'未正确筛选两份核对进度')
 await click('核对进度（2）')
 const progressFor=kind=>document.querySelector('[aria-label="'+kind+'核对进度"]')?.innerText
 await wait(()=>progressFor('节奏')?.includes('第二章 孤灯'),'未显示上次核对章节')
 for(const [kind,checked,saved] of [['节奏',0,1],['伏笔',1,0]]){
   const summary=progressFor(kind)
   if(!['待核对 2','已核实 '+checked,'已保存 '+saved,'失败 1','进度保存于'].every(label=>summary?.includes(label)))throw Error(kind+'进度不符 '+summary)
 }
 const statusButton=(kind,state)=>Array.from(document.querySelectorAll('[aria-label="'+kind+'核对进度"] button')).find(el=>el.innerText.startsWith(state+' '))
 if(!statusButton('节奏','已核实')?.disabled)throw Error('零章状态不应可跳转')
 for(const [kind,state,count,chapter] of [['节奏','待核对',2,'江畔'],['节奏','已保存',1,'孤灯'],['伏笔','失败',1,'空章'],['伏笔','已核实',1,'孤灯']]){
   statusButton(kind,state).click()
   await wait(()=>filter()?.value===state&&document.querySelectorAll('.side-list button').length===count&&document.querySelector('.side-list button.on')?.innerText.includes(chapter),'状态定位失败 '+kind+state)
   if(state==='已保存'&&!button('本章已保存')?.disabled)throw Error('已保存状态丢失')
   await click('管理书目与授权')
   await click('核对进度（2）')
   await wait(()=>progressFor(kind),'未返回进度概览')
 }
 await click('继续核对「伏笔」')
 await wait(()=>filter()?.value==='','状态跳转覆盖了原进度')
 await wait(()=>title()?.value==='暗藏的来信','重开后伏笔标题丢失')
 if(document.querySelector('[aria-label="资料来源"]').value!==source)throw Error('继续核对时选错原稿')
 if(button('本章已保存'))throw Error('节奏保存状态串到伏笔')
 const cards=await app.SearchNotes(book.id,'')
 if(cards.length!==1||cards[0].title!=='江畔灯影'||!cards[0].evidence.includes('夜鸟飞过'))throw Error('素材卡与核实内容不符')
 await click('我的素材卡')
 const src=(await app.GetCatalogEntry(book.id,entry)).sources.find(s=>s.id===source)
 await app.UpdateGrant(book.id,source,src.revision,{...grant,holder:'新授权人'})
 if((await app.SearchCatalog(book.id,'渡口',false)).entries[0].reviewCount!==0)throw Error('更新授权后书单仍显示旧进度')
 await click('拆书分析')
 await wait(()=>button('本地分析'),'更新授权后无法重新分析')
 if(title()||filter()||button('继续上次核对'))throw Error('授权变更后仍显示旧结果')
 await click('创作中心')
 await click('继续写作')
 for(const tab of ["AI 对话","世界观","人物中心","知识图谱","灵感素材库","智能记忆","模型中心"]){
 await click(tab)
 if(tab==="模型中心"){
 await click("添加连接")
 await click("填入本地千问")
 await click("保存连接")
 await wait(()=>document.querySelector("main").innerText.includes("heartpen-qwen"),"本地预设未保存")
 const [p]=await window.go.main.App.ListProviders()
 if(p.channel!=="local"||p.url!=="http://127.0.0.1:18521/v1"||p.input!==0||p.output!==0||p.hasKey)throw Error("本地预设参数错误")
 }
 for(const sub of document.querySelectorAll('.subnav button')){
 sub.click();await pause(120)
 if(!document.querySelector('main')?.innerText.trim())throw Error('页面异常 '+tab+sub.innerText)
 }
 }
 await click("创作中心")
 await click("继续写作")
 await wait(area,'重开失败')
 input(area(),'退出时输入🌧\n第二行')
 window.runtime.EventsEmit('smoke:result','通过')
 }catch(e){window.runtime.EventsEmit('smoke:result',String(e))}
})()`)
	}
	timer := time.AfterFunc(45*time.Second, func() { t.Error("桌面端超时"); runtime.EventsEmit(a.Store.Ctx, "editor:closed") })
	defer timer.Stop()
	testutil.Must(t, wails.Run(opts))
	// WebView2 在窗口退出后异步释放测试配置目录。
	time.Sleep(500 * time.Millisecond)
	desktop.Close(a)
	select {
	case msg := <-result:
		if msg != "通过" {
			t.Fatal(msg)
		}
	default:
		t.Fatal("未收到测试结果")
	}
	if second || recovery || graph || novel {
		return
	}
	a, e = desktop.Open(root)
	testutil.Must(t, e)
	defer desktop.Close(a)
	ps, e := a.ListProjects()
	testutil.Must(t, e)
	if len(ps) != 1 {
		t.Fatal(ps)
	}
	list, e := a.ListSections(ps[0].ID)
	testutil.Must(t, e)
	if len(list) != 2 {
		t.Fatal(list)
	}
	for i, title := range []string{"退出时输入🌧", "新的段落"} {
		c, e := a.ReadChapter(ps[0].ID, list[i].ID)
		testutil.Must(t, e)
		if c.Blocks[0].Text != title {
			t.Fatal(c)
		}
	}
}
