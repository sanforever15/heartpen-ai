//go:build production && desktop && smoke

package main

import (
	"context"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	com "golang.org/x/sys/windows"
	"os"
	osruntime "runtime"
	"testing"
	"time"
)

func TestDesktop(t *testing.T) {
	osruntime.LockOSThread()
	defer osruntime.UnlockOSThread()
	must(t, com.CoInitializeEx(0, com.COINIT_APARTMENTTHREADED))
	defer com.CoUninitialize()
	root := t.TempDir()
	a, e := openApp(root)
	must(t, e)
	second := os.Getenv("HEARTPEN_TEST_READER") == "1"
	if second {
		defer a.close()
		b, e := a.CreateProject(Project{Title: "双窗口", Mode: "短篇"})
		must(t, e)
		_, e = a.SaveDraft(b.ID, b.LastID, 0, []Block{{"p", "只读验证"}}, newID())
		must(t, e)
		a, e = openApp(root)
		must(t, e)
	}
	opts := a.window()
	opts.StartHidden = true
	opts.SingleInstanceLock = nil
	opts.Windows = &windows.Options{WebviewUserDataPath: t.TempDir()}
	result := make(chan string, 2)
	opts.OnDomReady = func(ctx context.Context) {
		runtime.EventsOn(ctx, "smoke:result", func(args ...any) {
			msg := args[0].(string)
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
 await click("双窗口")
 await click("双窗口")
 if(!button('第一章'))throw Error('只读目录被清空')
 await wait(()=>document.querySelector('article')?.innerText.includes('只读验证'),'只读窗口未显示最新正文')
 if(window.go.main.App || document.querySelector('textarea') || window.go.main.Reader.SaveDraft)throw Error('只读窗口暴露编辑能力')
 window.runtime.EventsEmit('smoke:result','通过')
 return
 }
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
 await click('定稿')
 await click('确认定稿 · 0 条事实')
 const summary=()=>document.querySelector('textarea[aria-label="前情摘要"]')
 await wait(summary,'无摘要')
 input(summary(),'这是一份人工编辑的摘要')
 await click('确认保存')
 await click('离线重建')
 await wait(()=>summary()&&summary().value!=='这是一份人工编辑的摘要','重建后仍显示旧摘要')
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
	timer := time.AfterFunc(45*time.Second, func() { t.Error("桌面端超时"); runtime.EventsEmit(a.ctx, "editor:closed") })
	defer timer.Stop()
	must(t, wails.Run(opts))
	// WebView2 在窗口退出后异步释放测试配置目录。
	time.Sleep(500 * time.Millisecond)
	a.close()
	select {
	case msg := <-result:
		if msg != "通过" {
			t.Fatal(msg)
		}
	default:
		t.Fatal("未收到测试结果")
	}
	if second {
		return
	}
	a, e = openApp(root)
	must(t, e)
	defer a.close()
	ps, e := a.ListProjects()
	must(t, e)
	if len(ps) != 1 {
		t.Fatal(ps)
	}
	list, e := a.ListSections(ps[0].ID)
	must(t, e)
	if len(list) != 2 {
		t.Fatal(list)
	}
	for i, title := range []string{"退出时输入🌧", "新的段落"} {
		c, e := a.ReadChapter(ps[0].ID, list[i].ID)
		must(t, e)
		if c.Blocks[0].Text != title {
			t.Fatal(c)
		}
	}
}
