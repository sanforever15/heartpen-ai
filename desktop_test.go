//go:build production && desktop && smoke

package main

import (
	"context"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	com "golang.org/x/sys/windows"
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
 await click("新建作品")
 input(document.querySelector(".modal input"),"雾港")
 await click("创建并开始写作")
 const area=()=>document.querySelector('textarea.ed-body')
 await wait(area,'无写作台')
 input(area(),'第一行🌧\n第二行')
 await click("大纲与目录")
 await click("新增章节")
 input(document.querySelectorAll(".modal input")[1],"第二章")
 await click("保存")
 await click("章节写作台")
 await wait(area,'无法切章')
 await click("第二章")
 if(area().value!=='')throw Error('章节串稿')
 input(area(),'新的段落')
 const prompt=()=>document.querySelector('textarea[aria-label="对话指令"]')
 input(prompt(),'后章秘密')
 await click("第一章")
 if(prompt().value)throw Error('后章指令串稿')
 if(area().value!=='第一行🌧\n第二行')throw Error('原稿丢失')
 await click("保存版本")
 for(let n=0;n<10;n++){
 await click("第二章")
 if(prompt().value!=='后章秘密')throw Error('指令未恢复')
 await click("第一章")
 if(area().value!=='第一行🌧\n第二行')throw Error('快速切章丢稿')
 }
 for(const tab of ["AI 对话","世界观","人物中心","知识图谱","灵感素材库","智能记忆","模型中心"]){
 await click(tab)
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
	timer := time.AfterFunc(25*time.Second, func() { t.Error("桌面端超时"); runtime.EventsEmit(a.ctx, "editor:closed") })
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
