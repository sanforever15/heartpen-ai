import { lazy, type Dispatch, type RefObject, type SetStateAction, Suspense, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { FileDiff, Plus, Send, Square, Star } from 'lucide-react'
import { api, hasVisibleText, instructionError } from '../../desktop'
import { useApp } from '../../store'
import { Badge, Drawer, Empty, Modal, PageHead } from '../../ui'
import { noteRefs, setNoteRefs } from '../library/selection'
import { money, tasks, useModels } from '../models/useModels'
import { pre } from './messageStyle'

const Candidates = lazy(() => import('./Review'))
const OutlineProposal = lazy(() => import('./OutlineProposal').then(m=>({default:m.OutlineProposal})))
const memoryPage = { '前情摘要': 'M01', '一致性检查': 'M04' }
type ChatHit = {id:string, chapter:string, thread:string, task:string, stamp:string, prompt:boolean, excerpt:string, turns?:number, reusable?:boolean}
type Instruction = {task:string, text:string, planCount?:number, source?:string, id?:string, favorite?:boolean, archived?:boolean, selection?:{text:string}}
type ChatPage = {items:ChatHit[], more:boolean, error?:string}
type NoteRef = {id:string, title:string, blocked:boolean, allowed?:string[]}
type ThreadPage = {items:any[], page:number, more:boolean}
type ChatSearch = {query:string, page:number, all:boolean, target?:ChatHit}
type ReadingPoint = {id:string, prompt:boolean, fraction:number}
const emptySearch:ChatSearch = {query:'', page:0, all:false}
const allFavorites = {query:'', task:'', page:0}

function readingPoint(el:HTMLElement):ReadingPoint|undefined {
  const bounds=el.getBoundingClientRect()
  const middle=(bounds.top+bounds.bottom)/2
  const items=Array.from(el.querySelectorAll<HTMLElement>('.msg'))
  const item=items.find(m=>m.getBoundingClientRect().bottom>=middle) ?? items[items.length-1]
  if(!item)return
  const rect=item.getBoundingClientRect()
  if(rect.height)return {id:item.dataset.run,prompt:item.classList.contains('user'),
    fraction:Math.min(1,Math.max(0,(middle-rect.top)/rect.height))}
}

function savedPoint(key:string):ReadingPoint|undefined {
  try {
    const p=JSON.parse(localStorage.getItem(key))
    if(typeof p?.id==='string' && p.id.length>0 && p.id.length<=100 && typeof p.prompt==='boolean' &&
      Number.isFinite(p.fraction) && p.fraction>=0 && p.fraction<=1)return p
  } catch { /* 本机记录不可用时打开最近会话。 */ }
}

export function DesktopAI() {
  const { page, book, chapter, observer } = useApp()
  if (!chapter) return <Empty title="请先打开章节" />
  const key = [book, chapter.id, observer, page].join('/')
  if (page === 'A04' || page === 'A05') return <Suspense fallback={<p role="status">正在打开审阅页…</p>}>
    <Candidates key={key} plot={page === 'A05'} />
  </Suspense>
  return <ChatWorkspace key={JSON.stringify([book,observer])} chapterId={chapter.id} />
}

function ChatWorkspace({chapterId,instructionRef}:{chapterId:string,instructionRef?:RefObject<HTMLTextAreaElement>}) {
  const {draft}=useApp()
  const [search,setSearch] = useState<ChatSearch>(()=>draft.chatView?.search ?? emptySearch)
  const previous=useRef(chapterId)
  useEffect(()=>{
    if(previous.current!==chapterId)setSearch(current=>current.all ? current : emptySearch)
    previous.current=chapterId
  },[chapterId])
  return <Chat key={chapterId} compact={!!instructionRef} instructionRef={instructionRef} search={search} setSearch={setSearch} />
}

export function DesktopChatPanel({instructionRef}:{instructionRef:RefObject<HTMLTextAreaElement>}) {
  const { book, chapter, observer } = useApp()
  return chapter && <ChatWorkspace chapterId={chapter.id} instructionRef={instructionRef} key={[book, chapter.id, observer].join('/')} />
}

function Chat({ compact, instructionRef, search, setSearch }:{
  compact:boolean, instructionRef?:RefObject<HTMLTextAreaElement>, search:ChatSearch, setSearch:Dispatch<SetStateAction<ChatSearch>>
}) {
  const { go, book, chapter, sections, switchChapter, busy:switching, draft, setDraft, fillInstruction, sel, flush, saveState, composing, observer = '作者' } = useApp()
  const { defaults, usable } = useModels()
  const [recent,setRecent] = useState<ChatPage>()
  const [otherPage,setOtherPage] = useState<ChatPage>()
  const [sent,setSent] = useState('')
  const {query,page,all} = search
  const chosen = search.target?.chapter===chapter.id ? search.target : undefined
  const rangeName = all ? '全书' : '本章'
  const keyword = query.trim()
  const target = keyword ? chosen : undefined
  const firstPage = !keyword && !all && !page
  const results = firstPage ? recent : otherPage
  const [latest, setLatest] = useState<any[]>([])
  const [hasEarlier,setHasEarlier] = useState(false)
  const [past,setPast] = useState<ThreadPage>()
  const [reading,setReading] = useState(false)
  const historyRequest = useRef(0)
  const messages = past?.items ?? latest
  const [pending, setPreview] = useState<any>()
  const [recovery,setRecovery] = useState<Instruction>()
  const [favorites,setFavorites] = useState<typeof allFavorites>()
  const [favoriteResults,setFavoriteResults] = useState<ChatPage>()
  const favoriteWord = favorites?.query.trim()
  const availableTasks = tasks.filter(t=>observer==='作者'||t==='构思'||t==='剧情推演')
  const pageInput = useRef<HTMLTextAreaElement>(null)
  const input = instructionRef ?? pageInput
  const [checking, setChecking] = useState(null)
  const [proposal, setProposal] = useState<any>()
  const [pair,compare] = useState<{original:any,id:string}>()
  const comparison = pair && latest.find(r=>r.id===pair.id)
  const [recall, setRecall] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [refs, setRefs] = useState(() => observer === '作者' ? noteRefs(book) : [])
  // 引用由全书共享，其他章节或素材页替换过清单后不能覆盖新选择。
  const beforeFilter = draft.beforeFilter?.kept===noteRefs(book) ? draft.beforeFilter : undefined
  const [checked,setChecked] = useState<{refs:string[], provider:string, notes:NoteRef[], error?:string}>()
  const [refModel,setRefModel] = useState('')
  const [confirmingRefs,setConfirmingRefs] = useState(false)
  const scroll = useRef<HTMLDivElement>(null)
  const [away,setAway] = useState(false)
  const resume = useRef<ReadingPoint>(draft.chatView?.point)
  const task = observer !== '作者' && draft.task !== '剧情推演' ? '构思' : draft.task || '构思'
  const model = draft.model || defaults[task] || ''
  const memory = memoryPage[task]
  const needsSelection = (task==='改写'||task==='润色')&&!hasVisibleText(sel?.text??'')
  const selected = !memory && observer === '作者' ? sel : null
  const range = selected && (sel.start === sel.end ? '第 '+(sel.start+1)+' 段' : '第 '+(sel.start+1)+' 至 '+(sel.end+1)+' 段')
  const summary = selected && range+' · '+sel.count+' 字'
  const codex = usable.find(p=>p.id===model)?.channel==='codex'
  const canUse = usable.some(p => p.id === model)
  const provider = canUse ? model : ''
  const check = checked?.refs===refs && checked.provider===provider ? checked : undefined
  const missing = check && !check.error ? refs.length-check.notes.length : 0
  const choices = !memory && refs.length && check && !check.error && !missing &&
    (!provider || check.notes.some(n=>n.blocked))
    ? usable.map(p=>({p, count:check.notes.filter(n=>n.allowed?.includes(p.id)).length}))
      .filter(c=>c.count).sort((a,b)=>b.count-a.count) : undefined
  const matches = choices?.filter(c=>c.count===refs.length)
  const review = choices?.find(c=>c.p.id===refModel)
  const refWarning = memory || !refs.length ? '' : !check ? '正在核对素材授权…' : check.error ||
    (missing ? '部分引用已失效，移除后可继续核对。' : !matches ? '' :
      matches.length ? '以下模型可接收全部引用素材。' : choices.length ? '暂无模型可接收全部引用素材，可按模型选择保留的引用。' :
      '暂无模型可接收这些素材，请核对来源授权和模型配置。')
  const scope = JSON.stringify([book, chapter.id, observer])
  const positionKey='chat-position:'+scope
  const thread = chosen?.thread ?? (draft.threadScope === scope ? draft.thread : null) ?? recent?.items[0]?.thread ?? ''
  // 勾选时自动匹配最近六轮，逐轮排除后只允许使用当前草稿选定的编号。
  const pick = draft.history?.keep ? draft.history : undefined
  const contextChanged = pick && (pick.task!==task || (model && pick.model!==model) || (thread && pick.thread!==thread))
  const includeHistory = !!draft.history && !memory && !refs.length && !contextChanged
  const onlyTurns = includeHistory ? pick?.keep : undefined
  const skipped = onlyTurns ? Object.keys(pick.skips??{}).length : 0
  const carryHistory = includeHistory && onlyTurns?.length!==0
  const active = latest.find(r => r.status === 'running')
  const different = recovery?.text && draft.text && recovery.text !== draft.text
  const draftError = useMemo(()=>instructionError(draft.text || ''),[draft.text])
  const canPreview = canUse && !needsSelection && !busy && !draftError && !refWarning
  const combined = different ? draft.text+'\n'+recovery.text : ''
  const appendError = instructionError(combined)
  const update = patch => setDraft({ ...draft, ...patch })
  const fail = e => setError(String(e))

  useLayoutEffect(()=>{
    const el=scroll.current
    const save=()=>{
      const point=readingPoint(el)
      if(!point)return
      try {localStorage.setItem(positionKey,JSON.stringify(point))}
      catch { /* 记录阅读位置失败不阻止正文保存和退出。 */ }
    }
    const off=(window as any).runtime.EventsOn('editor:flush',save)
    return ()=>{off();save()}
  },[positionKey])

  function switchView() {
    const el=scroll.current
    const bounds=el.getBoundingClientRect()
    const mark=el.querySelector('mark')?.getBoundingClientRect()
    const keepHit=mark && mark.bottom>bounds.top && mark.top<bounds.bottom
    const point=!keepHit && (past || el.scrollHeight-el.clientHeight-el.scrollTop>2) ? readingPoint(el) : undefined
    const chatView={search:keepHit ? search : {...search,target:undefined},point}
    setDraft(current=>({...current,thread:thread||current.thread,threadScope:scope,chatView}))
    go(compact?'A01':'C03')
  }
  useEffect(()=>{
    if(!switching&&draft.chatView)setDraft(current=>({...current,chatView:undefined}))
  },[switching,draft.chatView])

  useEffect(()=>{
    if(switching || !search.target)return
    if(!chosen)setSearch({query,page,all})
    else if(draft.thread!==chosen.thread || draft.threadScope!==scope)
      setDraft(current=>({...current,thread:chosen.thread,threadScope:scope}))
  },[search.target,scope,switching])

  useEffect(()=>{
    setOtherPage(undefined)
    if(compact||firstPage)return
    let live=true
    const timer=window.setTimeout(()=>{
      const chapterId=all?'*':chapter.id
      const request=keyword ? api.SearchChat(book,chapterId,observer,keyword,page)
        : api.ListChatThreads(book,chapterId,observer,page)
      request.then(data=>{if(live)setOtherPage(data)})
        .catch(e=>{if(live)setOtherPage({items:[],more:false,error:String(e)})})
    },keyword?200:0)
    return ()=>{live=false;clearTimeout(timer)}
  },[book,chapter.id,observer,keyword,page,all,keyword && active?.id,sent])

  function chapterName(id:string) {
    const i=sections.findIndex(s=>s.id===id)
    if(i<0)return '章节已移除'
    return observer==='作者'?sections[i].title:'第 '+(i+1)+' 章'
  }

  function highlight(text:string,word=keyword) {
    const at=word ? text.indexOf(word) : -1
    return at<0 ? text : <>{text.slice(0,at)}<mark style={{background:'var(--amber-soft)',color:'var(--accent-d)'}}>{word}</mark>{text.slice(at+word.length)}</>
  }

  useEffect(()=>{
    setFavoriteResults(undefined)
    if(!favorites||recovery)return
    let live=true
    const timer=window.setTimeout(()=>{
      api.SearchFavoriteInstructions(book,observer,favorites.task,favoriteWord,favorites.page)
        .then((data:ChatPage)=>{
          if(!live)return
          if(favorites.page&&!data.items.length)setFavorites({...favorites,page:favorites.page-1})
          else setFavoriteResults(data)
        })
        .catch(e=>{if(live)setFavoriteResults({items:[],more:false,error:String(e)})})
    },favoriteWord?200:0)
    return ()=>{live=false;clearTimeout(timer)}
  },[book,observer,favorites,recovery])

  async function toggleFavorite() {
    setBusy(true)
    setError('')
    try {
      await api.SetInstructionFavorite(book,recovery.source,observer,recovery.id,!recovery.favorite)
      setRecovery(current=>current===recovery ? {...current,favorite:!current.favorite} : current)
    } catch(e){fail(e)}
    finally{setBusy(false)}
  }

  async function reuseInstruction(id:string,source:string) {
    setBusy(true)
    setError('')
    try {
      const original=await api.ReadChatInstruction(book,source,observer,id)
      setRecovery({...original,source,id})
    } catch(e){fail(e)}
    finally{setBusy(false)}
  }

  function restoreInstruction(text:string) {
    fillInstruction(recovery.task,text,recovery.task==='大纲规划' ? recovery.planCount || 3 : undefined)
    setFavorites(undefined)
    setRecovery(undefined)
    setError('')
    requestAnimationFrame(()=>input.current?.focus())
  }

  // 保存草稿可能更新版本号，按预览实际读取的版本核对正文。
  const form = useMemo(() => ({}), [task, model, thread, refs, recall, draft.text, draft.limit,
    includeHistory, draft.skipPlan, draft.planCount, sel?.start, sel?.end, sel?.from, sel?.to, sel?.text])
  const preview = pending && pending.form === form && pending.request.version === chapter.version &&
    saveState === 'saved' && canUse ? pending : null
  useEffect(() => {
    if (pending && !preview) {
      setPreview(null)
      setError('正文、选区或发送设置已变化，请重新预览。')
    }
  }, [pending, preview])

  useEffect(() => {
    if(preview?.historyEdit)setDraft(current=>({...current,history:preview.historyEdit}))
  }, [preview?.historyEdit])
  useEffect(() => {
    if(draft.history && (refs.length || contextChanged))
      setDraft(current=>({...current,history:false}))
  }, [refs,draft.history,contextChanged])
  useEffect(() => {
    closeRefReview()
    setChecked(undefined)
    if (memory || !refs.length) return
    let live=true
    api.CheckNoteRefs(book,provider,refs)
      .then((notes:NoteRef[])=>{if(live)setChecked({refs,provider,notes})})
      .catch(e=>{if(live)setChecked({refs,provider,notes:[],error:String(e)})})
    return ()=>{live=false}
  }, [book,provider,refs,memory])
  function closeRefReview() {
    setRefModel('')
    setConfirmingRefs(false)
  }
  useEffect(()=>{
    if(!confirmingRefs || !check || (!refModel && !missing))return
    let live=true
    api.CheckNoteRefs(book,refModel||check.provider,check.refs).then((notes:NoteRef[])=>{
      if(!live)return
      if(notes.length!==check.notes.length || notes.some((n,i)=>{
        const prior=check.notes[i]
        const wasBlocked=missing ? prior.blocked : !prior.allowed?.includes(refModel)
        return n.id!==prior.id || n.title!==prior.title || n.blocked!==wasBlocked
      }))throw Error('素材或授权已变化，已保留原引用，请重新核对。')
      const keep=notes.filter(n=>missing||!n.blocked).map(n=>n.id)
      closeRefReview()
      setNoteRefs(book,keep)
      setRefs(keep)
      setDraft(current=>({...current,model:missing?current.model:refModel,
        beforeFilter:{refs:check.refs,kept:keep,model:current.model,missing}}))
    }).catch(e=>{
      if(live){closeRefReview();fail(e);setRefs([...check.refs])}
    })
    return ()=>{live=false}
  },[book,check,refModel,confirmingRefs,missing])
  useEffect(() => {
    let live = true
    const point=!chosen && !draft.chatView && draft.threadScope!==scope && !sent ? savedPoint(positionKey) : undefined
    const restore=point ? api.ChatThreadForRun(book,chapter.id,observer,point.id).catch(()=> '') : ''
    Promise.all([api.ListChatThreads(book,chapter.id,observer,0),restore])
      .then(([data,previous])=>{
        if(!live)return
        if(previous){
          resume.current=point
          setDraft(current=>current.threadScope===scope ? current : {...current,thread:previous,threadScope:scope})
        }
        setRecent(data)
      })
      .catch(e=>{if(live){setRecent({items:[],more:false,error:String(e)});if(compact)fail(e)}})
    return () => { live = false }
  }, [book,chapter.id,observer,sent])

  // 保留最新页的流式订阅，翻阅历史时仍可停止生成。
  useEffect(()=>{
    let live=true
    setLatest([])
    setHasEarlier(false)
    if(thread)api.ReadThreadPage(book,chapter.id,observer,thread,'',0).then((data:ThreadPage)=>{
      if(!live)return
      setLatest(data.items)
      setHasEarlier(data.more)
    }).catch(e=>{if(live)fail(e)})
    return ()=>{live=false}
  },[thread])

  async function readHistory(page:number,focus='') {
    const request=++historyRequest.current
    if(!page&&!focus){setPast(undefined);setReading(false);return}
    setReading(true)
    try {
      const data:ThreadPage=await api.ReadThreadPage(book,chapter.id,observer,thread,focus,page)
      if(request===historyRequest.current)setPast(data.page ? data : undefined)
    } catch(e){if(request===historyRequest.current)fail(e)}
    finally{if(request===historyRequest.current)setReading(false)}
  }
  useEffect(()=>{
    setPast(undefined)
    if(!thread)return
    const focus=resume.current?.id ?? target?.id
    readHistory(0,focus && !latest.some(r=>r.id===focus) ? focus : '')
    return ()=>{historyRequest.current++;resume.current=undefined}
  },[thread,chosen,sent])

  useEffect(() => {
    if(!active)return
    let live = true
    const visible = r => r.request.chapterId === chapter.id && r.request.observer === observer && r.request.thread === thread
    function sync(id: string) {
      api.GetRun(book, id).then(r => {
        if (live && visible(r)) setLatest(rows => rows.map(old => old.id === id && old.seq <= r.seq ? r : old))
      }).catch(fail)
    }
    const off = (window as any).runtime?.EventsOn('run:event', event => {
      if (event.projectId !== book || event.runId !== active?.id) return
      if (event.type !== 'delta') return sync(event.runId)
      setLatest(rows => rows.map(r => {
        if (r.id !== event.runId || r.status !== 'running' || r.seq >= event.seq) return r
        if (r.seq + 1 !== event.seq) return r
        return { ...r, seq: event.seq, text: r.text + event.payload.text }
      }))
    })
    const timer = window.setInterval(() => sync(active.id), 1200)
    sync(active.id)
    return () => { live = false; off?.(); clearInterval(timer) }
  }, [book, thread, active?.id])
  function trackScroll(el:HTMLDivElement) {
    setAway(el.scrollHeight-el.clientHeight-el.scrollTop>2)
  }
  function jumpToLatest() {
    setAway(false)
    if(target)setSearch({query,page,all})
    if(past)readHistory(0)
    else scroll.current.scrollTop=scroll.current.scrollHeight
  }

  // 同一轮的增量和轮询只在读到底部时跟随，不反复定位搜索结果。
  useLayoutEffect(()=>{
    if(!past&&!away)scroll.current.scrollTop=scroll.current.scrollHeight
  },[messages])

  const lastId=messages[messages.length-1]?.id
  useLayoutEffect(() => {
    const el=scroll.current
    if(!el)return
    const point=resume.current
    if(point){
      const item=Array.from(el.querySelectorAll<HTMLElement>(point.prompt?'.msg.user':'.msg.ai')).find(m=>m.dataset.run===point.id)
      if(item){
        const rect=item.getBoundingClientRect()
        el.scrollTop+=rect.top+rect.height*point.fraction-el.getBoundingClientRect().top-el.clientHeight/2
        resume.current=undefined
        trackScroll(el)
        return
      }
    }
    const mark=target && el.querySelector('mark')
    if(mark)mark.scrollIntoView({block:'center'})
    else el.scrollTop=past ? 0 : el.scrollHeight
    trackScroll(el)
  }, [lastId,target])

  async function prepare(recheck=false) {
    setBusy(true)
    setError('')
    try {
      await flush()
      const planCount=task==='大纲规划'?Number(draft.planCount??3):undefined
      if(task==='大纲规划'&&(!Number.isInteger(planCount)||planCount<1||planCount>30))throw Error('请规划 1 至 30 章')
      const current = await api.ReadChapter(book, chapter.id)
      const s = selected
      const selection = s && {
        first: current.blocks[s.start]?.id, last: current.blocks[s.end]?.id,
        from: s.from ?? 0, to: s.to ?? current.blocks[s.end]?.text.length,
        text: s.text,
      }
      const previewContext = recheck ? api.PreviewAvailableHistory : api.PreviewContext
      const result = await previewContext({
        projectId: book, chapterId: chapter.id, version: current.version, selection, planCount,
        text: draft.text || '', providerId: model, observer, refs:memory?[]:refs, task, thread,
        limit: Number(draft.limit || 2048), history: carryHistory, onlyTurns:carryHistory?onlyTurns:undefined,
        recall: observer==='作者' && !memory ? recall.trim() : '',
        skipPlan: !!draft.skipPlan,
      })
      setPreview({ ...result, form, op: crypto.randomUUID(),
        historyEdit:result.historySkips ? {...pick,keep:result.request.onlyTurns??[],
          skips:{...pick.skips,...result.historySkips}} : undefined })
    } catch (e) { fail(e) }
    finally { setBusy(false) }
  }
  async function reviseHistory(toggle?:string) {
    const ids:string[]=preview.historyTurns?.map(turn=>turn.id) ?? []
    const initial:string[]=pick?.initial??ids
    const keep=toggle ? initial.filter(id=>id===toggle ? !ids.includes(id) : ids.includes(id)) : initial
    setBusy(true)
    setError('')
    try {
      const result=await api.PreviewContext({...preview.request,history:!!keep.length,onlyTurns:keep.length?keep:undefined})
      setPreview(current=>current?.id===preview.id ? {...result,form,op:crypto.randomUUID(),
        historyEdit:keep.length===initial.length ? true : {initial,keep,model,thread,task,skips:pick?.skips}} : current)
    } catch(e) {
      setPreview(null)
      fail(e)
    } finally {setBusy(false)}
  }
  async function alternate(r) {
    setBusy(true)
    setError('')
    try {
      await flush()
      const result=await api.PreviewContext({...r.request, providerId:model, history:false, onlyTurns:undefined, skipPlan:!!draft.skipPlan, recall:recall.trim()})
      setPreview({...result,form,op:crypto.randomUUID(),original:r})
    } catch(e){fail(e)}
    finally{setBusy(false)}
  }
  async function send() {
    if (composing.current) return fail('请先完成中文选词')
    setBusy(true)
    setError('')
    try {
      const id = await api.StartRun(preview.id, preview.token, preview.op)
      if(!preview.original && (beforeFilter||pick)){
        setPreview(null)
        setDraft(current=>({...current,beforeFilter:undefined,history:pick?false:current.history}))
      }
      const r = await api.GetRun(book, id)
      if(preview.original)compare({original:preview.original,id})
      else {
        setDraft(current => ({ ...current, thread: r.request.thread, threadScope: scope,
          ...(current.text === draft.text ? {text:'',beforeFill:undefined} : {}) }))
        setRecall(current => current === recall ? '' : current)
      }
      setSent(id)
      setSearch(current=>current.target===chosen ? {...current,target:undefined,page:current.query.trim()?current.page:0} : current)
      if(latest.length>=30)setHasEarlier(true)
      setLatest(rows => [...rows.filter(x => x.id !== id), r].slice(-30))
      setPreview(null)
    } catch (e) { fail(e) }
    finally { setBusy(false) }
  }
  const historyChanged = /^(?:Error: )?HISTORY_CHANGED /
  const warning = error && <div role="alert" className="callout bad wrap">{error.replace(historyChanged,'')}
    {historyChanged.test(error)&&!preview&&!!onlyTurns?.length&&<button className="btn sm" disabled={!canPreview||switching||!!active}
      onClick={()=>prepare(true)}>仅预览可用轮次</button>}
  </div>
  const panel = <aside className="chat-side" aria-label="随文对话" style={{ minWidth: 0 }}>
    {compact && <header><b>随文对话</b><button className="btn sm ghost" disabled={busy||reading||switching} onClick={switchView}>展开 ↗</button></header>}
    {(hasEarlier||past) && <div className="row sp wrap gap-sm sm" style={{padding:'6px 12px'}} role="group" aria-label="对话翻页">
      <button className="btn sm" disabled={reading||busy||!(past?.more??hasEarlier)} onClick={()=>readHistory((past?.page??0)+1)}>更早</button>
      <span className="muted" role="status">{reading?'读取中…':past?'倒数第 '+(past.page+1)+' 页':'最新消息'}</span>
      {past&&<button className="btn sm" disabled={reading||busy} onClick={()=>readHistory(past.page-1)}>较新</button>}
      {past&&<button className="btn sm" disabled={busy} onClick={jumpToLatest}>回到最新</button>}
    </div>}
    <div className="thread" ref={scroll} onScroll={e=>trackScroll(e.currentTarget)}>
      {!messages.length && <p className="sm muted">本章对话保存在作品中。每次仅发送预览列出的内容，历史消息不会自动外发。</p>}
      {messages.map(r => <div key={r.id} style={{ display: 'contents' }}>
        <div className="msg user" data-run={r.id} style={pre}>{r.request.task} · {target?.id===r.id && target.prompt ? highlight(r.request.text) : r.request.text || '按选定任务生成'}
          {(r.status==='completed'||r.importedFavorite)&&hasVisibleText(r.request.text||'')&&
            <button className="btn ghost sm" disabled={busy||switching||!!active} onClick={()=>reuseInstruction(r.id,chapter.id)}>复用指令</button>}
        </div>
        <div className="msg ai" data-run={r.id} style={pre}>
          <div className="xs muted">{r.status==='archived'?'来自备份 · 回复仅供查阅':r.destination}</div>
          {target?.id===r.id && !target.prompt ? highlight(r.text) : r.text}
          {r.status==='completed'&&!r.request.refs?.length&&!r.rejected?.length&&!r.undone&&!memoryPage[r.request.task]&&r.request.version===chapter.version&&canUse&&model!==r.request.providerId&&
            <div><button className="btn sm mt-sm" disabled={busy||!!active} onClick={()=>alternate(r)}>用当前模型重新预览同一指令</button></div>}
          {!!r.rejected?.length && <p className="sm muted">{r.status==='rejected'?'已拒绝整稿':'已拒绝 '+r.rejected.length+' 段'} · 此轮不再作为历史发送</p>}
          {r.status === 'running' && <span role="status"> 正在生成…</span>}
          {r.error && <p className="sm muted">{r.error}</p>}
          {['failed','cancelled','truncated'].includes(r.status) &&
            <button className="btn sm mt-sm" disabled={busy || !!active} onClick={()=>setRecovery(r.request)}>
              {r.request.text?'恢复指令':'恢复任务'}
            </button>}
          {r.status === 'completed' && r.request.task === '大纲规划' &&
            <div className="mt-sm">{r.inOutline ? '已采纳到大纲与目录' : <button className="btn sm" onClick={()=>setProposal(r)}>审阅大纲与章节</button>}</div>}
          {r.status === 'completed' && !['构思','大纲规划'].includes(r.request.task) && <div className="mt-sm">
            <button className="btn sm" onClick={() => { update({ review: r.id,reviewTask:r.request.task }); go(memoryPage[r.request.task] || (r.request.task === '剧情推演' ? 'A05' : 'A04')) }}><FileDiff size={13} />{memoryPage[r.request.task]?'核对结果':r.request.task === '剧情推演' ? '查看分支' : '审阅候选稿'}</button>
          </div>}
        </div>
      </div>)}
    </div>
    <div className="compose">
      {!preview && !favorites && !recovery && warning}
      {observer==='作者' && !memory && <label className="check sm"><input type="checkbox" checked={!draft.skipPlan} onChange={e=>update({skipPlan:!e.target.checked})}/>引用总纲、卷纲、章纲和场景{task==='大纲规划'?'，附前两章章纲结尾（各 120 字以内）':task==='续写'?'，空章续写时附上章定稿结尾':''}</label>}
      {observer==='作者' && !memory && <label className="label">本轮引用前章原文（选填，最多 5 段）
        <input className="input" maxLength={64} value={recall} onChange={e=>setRecall(e.target.value)} placeholder="输入关键词，从此前已定稿章节摘录，发送前可预览" />
      </label>}
      {!usable.length && <div className="callout warn sm">暂无可用模型<button className="btn sm" onClick={() => go('P01')}>配置连接</button></div>}
      {memory && <p className="callout warn sm">预览将包含本章全文、可见设定与前章摘要。不会附加选区或素材卡。</p>}
      {task==='大纲规划'&&<label className="row gap wrap sm">规划章数<input className="input" style={{width:80}} type="number" min={1} max={30} value={draft.planCount??3} onChange={e=>update({planCount:e.target.value})}/><span className="muted grow">每次 1 至 30 章，生成后可修改和勾选。</span></label>}
      {!memory && <label className="check sm">
        <input type="checkbox" disabled={!!refs.length} checked={carryHistory} onChange={e=>update({history:e.target.checked})}/>
        {refs.length?'引用素材时不携带历史对话，移除全部引用后可重新勾选。':
          onlyTurns?.length===0?'携带本会话历史（已全部排除，勾选后重新匹配）':
          onlyTurns?'携带本会话已选的 '+onlyTurns.length+' 轮（预览中可还原）':'携带本会话最近 6 轮（同版本、视角和模型，排除素材）'}
      </label>}
      {selected && <div className="excerpt">
        <div className="row sp"><b>{summary}</b>
          <button className="btn sm ghost" disabled={busy} onClick={()=>setChecking(selected)}>核对选区</button>
        </div>
        <div style={{whiteSpace:'nowrap',overflow:'hidden',textOverflow:'ellipsis'}}>{sel.text.match(/^.{0,100}/su)[0]}</div>
      </div>}
      {refWarning&&<div role="status" className="callout warn sm wrap">{refWarning}
        {matches?.map(({p})=><button key={p.id} className="chip" title={p.url} style={{overflowWrap:'anywhere'}}
          disabled={busy||switching||!!active} onClick={()=>update({model:p.id})}>切换到 {p.name} · {p.model}</button>)}
        {!!choices?.length&&!matches.length&&<button className="btn sm" disabled={busy||switching||!!active}
          onClick={()=>{setError('');setRefModel((choices.find(c=>c.p.id===provider)??choices[0]).p.id)}}>按模型核对</button>}
        {!!missing&&<button className="btn sm" disabled={confirmingRefs||busy||switching||!!active}
          onClick={()=>{setError('');setConfirmingRefs(true)}}>{confirmingRefs?'正在核对…':'移除失效引用（'+missing+'）'}</button>}
        {check&&<button className="btn sm" disabled={confirmingRefs} onClick={()=>setRefs([...refs])}>重新核对</button>}
      </div>}
      {!memory && !!refs.length && <div className="tag-cloud">{refs.map((id,i)=>{
        const note=check?.notes.find(n=>n.id===id)
        const label=note ? note.title+(note.blocked?' · 未授权':'') : '素材 '+(i+1)+(check&&!check.error?' · 已失效':'')
        return <button key={id} className="chip" aria-label={'移除引用 '+label} onClick={()=>{
          const next=refs.filter(x=>x!==id)
          setNoteRefs(book,next)
          setRefs(next)
        }}>{label} ×</button>
      })}</div>}
      <div className="row gap-sm wrap">{availableTasks.map(t =>
        <button className={'chip ' + (t === task ? 'on' : '')} key={t} onClick={() => update({ task: t, model: '' })}>{t}</button>)}
        {!memory&&beforeFilter&&<button className="chip" disabled={busy||switching||!!active||!!preview}
          title={'恢复筛选前的模型选择和 '+beforeFilter.refs.length+' 张引用，保留当前指令'} onClick={()=>{
            setNoteRefs(book,beforeFilter.refs)
            setRefs(beforeFilter.refs)
            update({model:beforeFilter.model,beforeFilter:undefined})
            setError('')
            requestAnimationFrame(()=>input.current?.focus())
          }}>{beforeFilter.missing?'撤销移除':'撤销引用筛选'}</button>}
        <button className="chip" disabled={busy||switching||!!active} onClick={()=>{setError('');setFavorites(allFavorites)}}><Star size={13}/>常用指令</button>
        {draft.beforeFill&&<button className="chip" disabled={busy||switching||!!active} title="恢复上次填入前的指令、任务和规划章数" onClick={()=>{
          update({...draft.beforeFill,beforeFill:undefined})
          setError('')
          requestAnimationFrame(()=>input.current?.focus())
        }}>撤销填入</button>}
      </div>
      {needsSelection&&<p className="sm muted" role="status">请在写作台选中需要{task}的正文，不能只选空白。</p>}
      {draftError&&<p id="instruction-error" className="callout warn sm" role="status">{draftError}</p>}
      <textarea ref={input} className="textarea" style={{ minHeight: 65 }} aria-label="对话指令" aria-invalid={!!draftError} aria-describedby={draftError?'instruction-error':undefined} value={draft.text || ''} placeholder={needsSelection?'可先填写修改要求':'输入指令，Ctrl + Enter 预览'} onChange={e => update({ text: e.target.value })} onKeyDown={e => {
        if (!e.nativeEvent.isComposing && e.ctrlKey && e.key === 'Enter') {
          e.preventDefault()
          if (canPreview && !active) prepare()
        }
      }} />
      <div className="row gap-sm">
        <select className="select" style={{ minWidth: 0 }} aria-label="本轮模型" value={canUse ? model : ''} onChange={e => update({ model: e.target.value })}>
          <option value="">选择模型</option>
          {usable.map(p => <option key={p.id} value={p.id}>{p.name} · {p.model}</option>)}
        </select>
        <input className="input" type="number" min={codex?16:1} max={16384} title="输出上限（tokens）" aria-label="输出上限" style={{ width: 80 }} value={draft.limit ?? 2048} onChange={e => update({ limit: e.target.value })} />
      </div>
      <div className="row sp">
        {memory ? <button className="btn ghost sm" onClick={()=>go(memory)}>返回智能记忆</button> : observer === '作者' ? <button className="btn ghost sm" onClick={() => go('L05')}>＋ 引用素材</button> : <span className="sm muted">仅使用可见设定</span>}
        {!past&&away&&<button className="btn sm" onClick={jumpToLatest}>回到最新</button>}
        {active ? <button className="btn" onClick={() => api.CancelRun(book, active.id).catch(fail)}><Square size={13} />停止</button>
          : <button className="btn primary" disabled={!canPreview} onClick={()=>prepare()}><Send size={13} />预览并发送</button>}
      </div>
    </div>
    {review&&<Modal title="按模型核对引用" onClose={closeRefReview} footer={<>
      <button className="btn" onClick={closeRefReview}>取消</button>
      <button className="btn primary" disabled={confirmingRefs||busy||switching||!!active}
        onClick={()=>setConfirmingRefs(true)}>{confirmingRefs?'正在核对…':'确认保留 '+review.count+' 张'}</button>
    </>}>
      <select className="select" aria-label="核对接收模型" value={refModel} disabled={confirmingRefs} onChange={e=>setRefModel(e.target.value)}>
        {choices.map(({p,count})=><option key={p.id} value={p.id}>保留 {count}/{refs.length} 张 · {p.name} · {p.model}{p.id===provider?'（当前）':''}</option>)}
      </select>
      <p className="muted sm mt-sm" style={{overflowWrap:'anywhere'}}>{review.p.url}</p>
      <ol>{check.notes.map((n,i)=>{
        const keep=n.allowed?.includes(refModel)
        return <li className="row gap mt-sm" key={n.id}>
          <span className="grow" style={{overflowWrap:'anywhere'}}>{i+1}. {n.title}</span>
          <Badge tone={keep?'green':'amber'}>{keep?'保留':'移除'}</Badge>
        </li>
      })}</ol>
      <p className="sm mt" role="status">确认后使用所选模型，按原顺序保留 {review.count} 张，移除 {refs.length-review.count} 张引用。素材库不变，不会自动发送。</p>
    </Modal>}
    {favorites && !recovery && <Drawer title="常用指令" sub="本书当前视角 · 按收藏时间从新到旧" onClose={()=>setFavorites(undefined)}
      footer={(favorites.page>0||favoriteResults?.more)&&<>
        <button className="btn sm" disabled={busy||!favorites.page} onClick={()=>setFavorites({...favorites,page:favorites.page-1})}>上一页</button>
        <span role="status">第 {favorites.page+1} 页</span>
        <button className="btn sm" disabled={busy||!favoriteResults?.more} onClick={()=>setFavorites({...favorites,page:favorites.page+1})}>下一页</button>
      </>}>
      {warning}
      <input className="input" type="search" aria-label="搜索常用指令" placeholder="搜索指令全文" value={favorites.query}
        onChange={e=>setFavorites({...favorites,query:e.target.value,page:0})}/>
      <div className="row sp mt-sm">
        <select className="select" style={{width:'auto'}} aria-label="按任务筛选常用指令" value={favorites.task}
          onChange={e=>setFavorites({...favorites,task:e.target.value,page:0})}>
          <option value="">全部任务</option>
          {availableTasks.map(t=><option key={t}>{t}</option>)}
        </select>
        {(favorites.query||favorites.task)&&<button className="btn ghost sm" onClick={()=>setFavorites(allFavorites)}>清除筛选</button>}
      </div>
      {!favoriteResults?.items.length&&<p role="status" className="muted sm mt">{!favoriteResults?'读取中…':favoriteResults.error||
        (favoriteWord||favorites.task?'未找到符合条件的常用指令。':'在已完成的对话里点击“复用指令”，再点击“收藏指令”即可加入这里。')}</p>}
      <div className="side-list mt-sm" key={favorites.page}>{favoriteResults?.items.map(hit=>
        <button key={hit.id} disabled={busy} onClick={()=>reuseInstruction(hit.id,hit.chapter)}>
          <span className="grow" style={pre}><span className="sm muted">{chapterName(hit.chapter)} · {hit.task}</span><br/>{highlight(hit.excerpt,favoriteWord)}</span>
        </button>)}</div>
    </Drawer>}
    {recovery && <Modal title={recovery.source?'复用'+recovery.task+'指令':'恢复'+recovery.task+'任务'} onClose={()=>setRecovery(undefined)}
      footer={<><button className="btn" onClick={()=>setRecovery(undefined)}>取消</button>
        {different && <button className="btn" onClick={()=>restoreInstruction(recovery.text)}>替换当前指令</button>}
        <button className="btn primary" disabled={!!appendError} onClick={()=>restoreInstruction(combined || recovery.text || draft.text || '')}>
          {different?'追加原指令':recovery.source?'填入指令':'恢复到输入框'}
        </button></>}>
      {warning}
      {appendError&&<p role="status" className="callout warn sm">无法追加。{appendError}</p>}
      {recovery.source && <div className="callout info row sp wrap gap-sm">
        <span className="grow" style={pre}>来源 · {chapterName(recovery.source)}<br/>用于 · {chapterName(chapter.id)}（当前会话）</span>
        <button className="btn sm" aria-pressed={!!recovery.favorite} disabled={busy} onClick={toggleFavorite}>
          <Star size={14} fill={recovery.favorite?'currentColor':'none'}/>{recovery.favorite?'取消收藏':'收藏指令'}
        </button>
      </div>}
      {recovery.archived&&<p className="callout warn mt-sm">这条指令来自扩展备份。请核对内容后再填入，原回复仅供查阅。</p>}
      {draft.text && <><h4>当前未发送的指令</h4><p className="card mt-sm" style={pre}>{draft.text}</p></>}
      <h4 className="mt">原指令</h4><p className="card mt-sm" style={pre}>{recovery.text || '原任务没有附加指令，将保留当前输入。'}</p>
      {observer==='作者' && recovery.selection && <details className="mt-sm">
        <summary>查看原选区 · 仅供核对</summary>
        <p style={{...pre,maxHeight:140,overflow:'auto'}}>{recovery.selection.text}</p>
      </details>}
      {recovery.task==='大纲规划' && <p className="mt-sm">恢复规划章数 · {recovery.planCount || 3} 章</p>}
      {memoryPage[recovery.task] ? <p className="callout warn mt">重新预览将包含当前章全文。</p> :
        observer==='作者' && (sel ? <><h4 className="mt">本轮使用当前选区</h4>
          <p style={{...pre,maxHeight:140,overflow:'auto'}}>{sel.text}</p></> :
          <p className="callout info mt">{recovery.task==='续写'?'当前未选正文，将从章末续写。':recovery.task==='改写'||recovery.task==='润色'?'请在写作台重新选中正文。':'本轮未选正文。'}</p>)}
      <p className="sm muted mt">填入后可继续编辑，不会自动发送。将关闭历史引用，原回复、原选区和原素材不会带入。请重新预览并核对本轮模型和引用内容，发送可能产生费用。</p>
    </Modal>}
    {selected && checking === selected && <Drawer title="选区原文" width={540} onClose={()=>setChecking(null)}
      sub={chapter.title+' · '+summary}
      footer={<><button className="btn" onClick={()=>setChecking(null)}>返回对话</button>
        <button className="btn primary" onClick={()=>{setChecking(null);go('C03',{selection:true})}}>定位到正文</button></>}>
      <article style={pre}>{sel.text}</article>
    </Drawer>}
    {proposal&&<Suspense fallback={<p role="status">正在打开大纲审阅…</p>}>
      <OutlineProposal run={proposal} close={()=>setProposal(undefined)} />
    </Suspense>}
    {comparison&&<Drawer title="同一指令 · 模型对照" width={880} onClose={()=>compare(undefined)}>
      <div className="grid g2">{[pair.original,comparison].map(r=><section className="card" key={r.id}><h4 style={pre}>{r.destination}</h4><p style={pre}>{r.text || (!r.error && '生成中…')}</p>{r.error && <p role="status" className="callout warn">{r.error}</p>}</section>)}</div>
    </Drawer>}
    {preview && <Drawer title="发送前预览" width={540} onClose={() => !busy && setPreview(null)} sub={chapter.title + ' · v' + preview.request.version + ' · 5 分钟内有效'}
      footer={<><button className="btn" disabled={busy} onClick={() => setPreview(null)}>返回修改</button><button className="btn primary" disabled={busy} onClick={send}>确认发送</button></>}>
      {warning}
      <h4>接收方</h4><p style={pre}>{preview.destination}</p>
      {preview.original&&<p className="callout info">复用原指令与选区，按当前设定重建上下文。不会附带原模型回复或历史对话。</p>}
      {!preview.original&&onlyTurns&&<div className="callout info mt sm wrap" role="status">
        <div style={{width:'100%'}}>
          主动排除 {pick.initial.length-preview.turns-skipped} 轮。{skipped>0&&'已跳过 '+skipped+' 轮。'}返回修改后保留选择。
          <div className="row wrap gap-sm mt-sm">
            {pick.initial.map((id,i)=>!onlyTurns.includes(id)&&!pick.skips?.[id]&&
              <button key={id} className="chip" disabled={busy} aria-label={'恢复初次预览倒序第 '+(i+1)+' 轮'}
                onClick={()=>reviseHistory(id)}>恢复第 {i+1} 轮</button>)}
            <button className="btn sm" disabled={busy} onClick={()=>reviseHistory()}>{skipped?'尝试还原全部':'还原历史选择'}</button>
          </div>
          {skipped>0&&<ul className="mt-sm" aria-label="历史对话跳过原因">
            {pick.initial.map((id,i)=>pick.skips[id]&&<li key={id}>初次预览倒序第 {i+1} 轮 · {pick.skips[id]}</li>)}
          </ul>}
        </div>
      </div>}
      {preview.turns ? <details className="mt sm">
        <summary style={{cursor:'pointer'}}>核对本轮携带的 {preview.turns} 轮历史对话（从近到远）</summary>
        {preview.historyTurns.map((turn,i)=>{
          const number=onlyTurns ? pick.initial.indexOf(turn.id)+1 : i+1
          return <article key={turn.id} className="card mt-sm">
            <div className="row sp">
              <h4>倒序第 {number} 轮 · {turn.task}</h4>
              <button className="btn sm" disabled={busy} aria-label={'本次排除倒序第 '+number+' 轮'} onClick={()=>reviseHistory(turn.id)}>本次排除</button>
            </div>
            <p className="muted mt-sm">原指令</p>
            <p style={pre}>{turn.instruction||'（未填写指令）'}</p>
            <p className="muted mt-sm">模型回复</p>
            <p style={pre}>{turn.reply}</p>
          </article>
        })}
      </details> : <p className="sm mt">{preview.request.history?'已开启历史引用，本轮没有可带入的历史对话。':'本轮未携带历史对话。'}</p>}
      {preview.clipped && <p className="callout warn">已按上下文窗口精简章末、设定或对话，请核对下方实际内容。</p>}
      <p className="sm mt">保守预留输入 {preview.input} 词元，输出上限 {preview.request.limit} 词元</p>
      {preview.destination==='http://127.0.0.1:18521/v1 · heartpen-qwen'&&<div className="row gap">
        <button className="btn sm" disabled={busy} onClick={async()=>{
          setBusy(true)
          try { const count=await api.CountLocalInput(preview.id,preview.token);setPreview({...preview,count}) }
          catch(e){fail(e)} finally{setBusy(false)}
        }}>将本次预览交给本机千问分词</button>
        {preview.count>0&&<span role="status">实测输入 {preview.count} 词元</span>}
      </div>}
      {codex && <p className="callout warn mt">Codex CLI 将通过心笔AI向 OpenAI 发送一次预览内容，不开放工具调用。费用以回执为准，硬预算下禁止发送。</p>}
      <div className="callout warn mt-sm">预计预留 {money(preview.cost, preview.currency)}。发送后可能计费。</div>
      <h4 className="mt">完整发送内容</h4><div className="card mt-sm sm" style={pre}>{preview.prompt}</div>
    </Drawer>}
  </aside>
  if (compact) return panel
  const listTitle = keyword ? '搜索结果' : rangeName+'会话'
  const emptyText = keyword ? '未找到相关对话' : rangeName+'暂无会话'
  const listStatus = !results ? '加载中…' : results.error || (results.items.length ? listTitle+' · 第 '+(page+1)+' 页' : emptyText)
  return <>
    <PageHead title="对话工作区" desc={chapterName(chapter.id) + ' · 与写作台共用当前会话'} actions={<button className="btn" disabled={busy||reading||switching} onClick={switchView}>收回到写作台</button>} />
    <div className="chat-page">
      <aside className="sess">
        <button className="btn sm" onClick={() => {setSearch(emptySearch);update({ thread: '', threadScope: scope })}}><Plus size={14} />新建会话</button>
        <input className="input mt" type="search" aria-label={'搜索'+rangeName+'对话'} placeholder={'搜索'+rangeName+'指令和回复'} value={query}
          onChange={e=>setSearch({query:e.target.value,page:0,all})} />
        <label className="check sm mt-sm"><input type="checkbox" checked={all}
          onChange={e=>setSearch({query,page:0,all:e.target.checked})}/>全书范围</label>
        <div className="row sp mt-sm">
          <span className="sm muted" role="status">{listStatus}</span>
          {query && <button className="btn ghost sm" onClick={()=>setSearch({...emptySearch,all})}>清空</button>}
        </div>
        <div className="side-list mt-sm">{results?.items.map(hit=>{
          const current=keyword ? target?.id===hit.id : hit.chapter===chapter.id && hit.thread===thread
          return <div key={hit.id} style={{display:'grid',minWidth:0}}>
            <button className={current?'on':''} aria-current={current} disabled={busy||switching} onClick={()=>{
              setSearch({...search,target:{...hit}})
              if(hit.chapter!==chapter.id)switchChapter(hit.chapter)
            }}>
              <span className="grow" style={pre}>{all&&<><b>{chapterName(hit.chapter)}</b><br/></>}
                <span className="xs muted">{hit.task} · {hit.turns ? hit.turns+' 轮' : hit.prompt?'指令':'回复'} · {hit.stamp}</span><br/>
                {keyword ? highlight(hit.excerpt) : hit.excerpt || '按选定任务生成'}</span>
            </button>
            {hit.reusable&&<button className="btn ghost sm" style={{justifySelf:'end',color:'var(--accent-d)'}}
              disabled={busy||switching||!!active} onClick={()=>reuseInstruction(hit.id,hit.chapter)}
              aria-label={'用于本章，复用'+chapterName(hit.chapter)+'的'+hit.task+'指令'}
              title="复用本轮指令，保留当前章节和会话">用于本章</button>}
          </div>
        })}</div>
        {(page>0||results?.more) && <div className="row sp mt-sm">
          <button className="btn sm" disabled={!page} onClick={()=>setSearch({...search,page:page-1})}>上一页</button>
          <button className="btn sm" disabled={!results?.more} onClick={()=>setSearch({...search,page:page+1})}>下一页</button>
        </div>}
      </aside>
      {panel}
    </div>
  </>
}
