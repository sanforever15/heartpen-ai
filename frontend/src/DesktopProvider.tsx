import { ReactNode, useEffect, useRef, useState } from 'react'
import { api, writer } from './desktop'
import { selection } from './pages/library/selection'
import { Ctx, moduleOf } from './store'

const newDraft=()=>({task:'改写',text:'',refs:[],words:600,perspective:'作者'})
type DraftTarget={chapter:string,block:string,paragraph:number,version:number,offset:number,query:string,number:number,total:number}
type EditorFocus=string|DraftTarget|{selection:true}|{retry:{version:number,offset:number,text:string,task:string,instruction:string}}

export function DesktopProvider({children}:{children:ReactNode}) {
  const [page,setPage]=useState('C01')
  const [books,setBooks]=useState<any[]>([])
  const [project,setProject]=useState<any>()
  const book=project?.id
  const [chapter,setChapter]=useState<any>()
  const [sections,setSections]=useState<any[]>([])
  const [observer,setObserver]=useState('作者')
  const [drafts,updateDrafts]=useState({})
  const scope=JSON.stringify([book,chapter?.id,observer])
  const draft=drafts[scope]??newDraft()
  const setDraft=(value:any,action?:'fill')=>updateDrafts(prev=>{
    const current=prev[scope]??newDraft()
    let next=typeof value==='function'?value(current):value
    if(current.beforeFilter && next.beforeFilter===current.beforeFilter &&
      (next.task!==current.task || next.model!==current.model))next={...next,beforeFilter:undefined}
    const {text,task,planCount}=current
    if(next.text===text&&next.task===task&&next.planCount===planCount)return {...prev,[scope]:next}
    const beforeFill=action==='fill' ? {text,task,planCount} : undefined
    return {...prev,[scope]:{...next,beforeFill}}
  })
  function fillInstruction(task:string,text:string,planCount?:number) {
    setDraft(current=>({...current,task,text,planCount:planCount??current.planCount,history:false}),'fill')
  }
  const [sel,setSel]=useState(null)
  const [prefs,setPrefs]=useState({fontSize:17,lineHeight:2,offline:false})
  const [providers,setProviders]=useState([])
  const [ui,setUi]=useState({})
  const [saveState,status]=useState('saved')
  const [toast,setToast]=useState(null)
  const [busy,setBusy]=useState(false)
  const [focus,setFocus]=useState<EditorFocus>('')
  const timer=useRef<number>()
  const session=useRef<ReturnType<typeof writer>>()
  const editor=useRef<HTMLTextAreaElement>(null)
  const projectId=useRef('')
  const lock=useRef(false)
  const composing=useRef(false)

  function showToast(text:any) {
    setToast({text:String(text)})
    clearTimeout(timer.current)
    timer.current=window.setTimeout(()=>setToast(null),5500)
  }
  async function run(task:()=>Promise<any>) {
    if(lock.current)return
    lock.current=true;setBusy(true)
    try {await task()} catch(e){showToast(e)}
    finally {lock.current=false;setBusy(false)}
  }
  async function flush() {
    if(composing.current) throw Error('请先完成中文选词')
    const current=session.current
    const el=editor.current
    await current?.flush()
    if(current && current===session.current && el && el===editor.current) {
      const c=current.current()
      await api.SaveCursor(projectId.current,c.id,{version:c.version,start:el.selectionStart,end:el.selectionEnd})
        .catch(()=>showToast('正文已保存，本次未能记录选区'))
    }
  }
  const refresh=async()=>setBooks(await api.ListProjects())
  function attach(id:string,c:any,list:any[]) {
    const next=writer(c,(chapter,op)=>api.SaveDraft(id,c.id,chapter.version,chapter.blocks,op),
      (state,current,error)=>{
        if(session.current!==next)return
        status(state);setChapter(current)
        if(error)showToast(error)
      })
    projectId.current=id
    session.current=next
    setChapter(c);setSections(list);status('saved');setSel(null);setFocus('')
  }
  async function load(id:string,cid:string){
    const list=await api.ListSections(id)
    const c=await api.ReadChapter(id,cid)
    attach(id,c,list)
  }
  async function openBook(id:string) {
    await flush()
    const p=await api.OpenProject(id)
    await load(p.id,p.lastId)
    setProject(p);setObserver('作者');setPage('C03')
  }
  async function reload(){
    const current=session.current
    if(!current || current.current().id!==chapter?.id || !book)return
    await flush()
    const before=current.current()
    const [list,c]=await Promise.all([api.ListSections(book),api.ReadChapter(book,chapter.id)])
    if(session.current===current && before===current.current())attach(book,c,list)
  }
  function switchChapter(cid:string,block:EditorFocus=''){
    return run(async()=>{
      await flush()
      await load(book,cid)
      if(block){setFocus(block);setPage('C03')}
    })
  }
  async function seekDraft(query:string,backward:boolean,replaced?:{paragraph:number,start:number,end:number}){
    const el=editor.current
    const prefix=el.value.slice(0,backward?el.selectionStart:el.selectionEnd).split('\n')
    await flush()
    const {items,total}=await api.StepDraft(book,query,chapter.id,replaced?.paragraph??prefix.length,replaced?.end??prefix[prefix.length-1].length,backward)
    const hit=items[0]
    if(!hit){showToast('正文中已找不到这个关键词');return}
    if(replaced&&hit.chapter===chapter.id&&hit.paragraph===replaced.paragraph&&hit.offset<replaced.end&&hit.offset+query.length>replaced.start){
      showToast('已绕回刚替换的位置，按 F3 可继续查找')
      return
    }
    if(hit.chapter!==chapter.id)await load(book,hit.chapter)
    setFocus({...hit,query,total})
  }
  const stepDraft=(query:string,backward:boolean)=>run(()=>seekDraft(query,backward))
  const saveVersion=()=>session.current.revise((c,op)=>api.CreateRevision(book,c.id,c.version,c.blocks,op))
  async function applyReplacement(scope:string,query:string,value:string,stamp:string,undo:boolean,selected?:string[],skipped?:Record<string,number[]>){
    if(composing.current||saveState!=='saved'||session.current.current()!==chapter)throw Error('正文已变化，请重新预览')
    if(undo)await api.UndoReplacement(book,stamp)
    else if(skipped)await api.ApplyReviewedReplacement(book,scope,query,value,stamp,selected,skipped)
    else if(selected)await api.ApplySelectedReplacement(book,query,value,stamp,selected)
    else await api.ApplyReplacement(book,scope,query,value,stamp)
    await load(book,chapter.id)
  }
  function replaceDraft(hit:DraftTarget,value:string,next:boolean){
    return run(async()=>{
      if(composing.current)throw Error('请先完成中文选词')
      if(!value||value===hit.query||/[\r\n\0]/.test(value))throw Error('请输入与原词不同的单行文字')
      const el=editor.current
      const start=el.selectionStart,end=el.selectionEnd
      const prefix=el.value.slice(0,start).split('\n')
      if(saveState!=='saved'||session.current.current()!==chapter||chapter.id!==hit.chapter||chapter.version!==hit.version||
        chapter.blocks[hit.paragraph-1]?.id!==hit.block||prefix.length!==hit.paragraph||prefix[prefix.length-1].length!==hit.offset||
        el.value!==paras.join('\n')||el.value.slice(start,end)!==hit.query)throw Error('正文或选区已变化，请重新定位')
      const bytes=new TextEncoder().encode(el.value.slice(0,start)+value+el.value.slice(end)).length
      if(bytes-(paras.length-1)>16*1024*1024)
        throw Error('替换后单章超过 16 MB，请先分章')
      el.setRangeText(value,start,end,'select')
      el.focus()
      setSel(null)
      session.current.edit(el.value)
      await saveVersion()
      if(next)await seekDraft(hit.query,false,{paragraph:hit.paragraph,start:hit.offset,end:hit.offset+value.length})
      else showToast('已替换当前选区，原文可在历史版本中查看')
    })
  }
  function go(code:string,target?:EditorFocus){
    return run(async()=>{
      await flush()
      if(code==='C01') {
        await refresh()
        await api.CloseProject()
        selection.review=undefined
        session.current=undefined;setProject(undefined);setChapter(undefined);setSections([]);setSel(null);updateDrafts({})
      } else if(book) setSections(await api.ListSections(book))
      if(target)setFocus(target)
      setPage(code)
    })
  }
  useEffect(()=>{
    const rt=(window as any).runtime
    const channels=()=>api.ListProviders().then(ps=>setProviders(ps.map(p=>({...p,status:p.enabled&&p.tested?'ok':''})))).catch(showToast)
    channels()
    window.addEventListener('providers-changed',channels)
    api.GetPreferences().then(setPrefs).catch(showToast)
    refresh().catch(showToast)
    const off=rt.EventsOn('editor:flush',()=>run(async()=>{
      await flush()
      rt.EventsEmit('editor:closed')
    }))
    rt.EventsEmit('editor:ready')
    return ()=>{off?.();window.removeEventListener('providers-changed',channels)}
  },[])
  const paras=chapter?.blocks.map(b=>b.text)??[]
  const value={
    desktop:true,editor,page,module:moduleOf(page),go,book,project,chapter,books,sections,paras,openBook,switchChapter,stepDraft,replaceDraft,applyReplacement,
    viewChapter:sections.findIndex(s=>s.id===chapter?.id)+1,setViewChapter:(n:number)=>switchChapter(sections[n-1].id),
    jump:switchChapter,focus,setFocus,observer,setObserver,sel,setSel,draft,setDraft,fillInstruction,prefs,setPrefs,providers,
    ui,open:(k:string,v=true)=>setUi(u=>({...u,[k]:v})),close:(k:string)=>setUi(u=>({...u,[k]:false})),
    toast,setToast,showToast,busy,run,flush,reload,refresh,saveState,savedAt:chapter?.updated,
    edit:(text:string)=>session.current.edit(text),composing,
    copy:()=>run(async()=>{
      const current=session.current.current()
      if(!await api.SaveCopy(paras.join('\n')))return
      showToast('已另存为 TXT')
      if(current!==session.current.current())return
      if(window.confirm('当前草稿已保存到独立文件。重新加载数据库中的章节？可从 TXT 副本找回未写入的文字。')){
        session.current.stop()
        await load(book,chapter.id)
      }
    }),
    manual:()=>run(async()=>{
      if(composing.current)throw Error('请先完成中文选词')
      await saveVersion()
      showToast('已保存新版本')
    })
  }
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}
