import { useEffect, useRef, useState } from 'react'
import { useApp } from '../../store'
import { Empty, Modal, PageHead } from '../../ui'
import { api } from '../../desktop'
import { money, useModels } from '../models/useModels'
import { selection, kinds, type Source, type Entry, type Resume } from './selection'

function chapterState(part:{status:string}, i:number, saved:Set<number>, reviewed:Set<number>) {
  return part.status==='failed'?'失败':saved.has(i)?'已保存':reviewed.has(i)?'已核实':'待核对'
}

function discardReview() {
  const review = selection.review
  selection.review = undefined
  if (review) api.CancelAnalysis(review.book,review.run).catch(() => {})
}

export function Analysis() {
  const { book, showToast, go, run: runTask } = useApp()
  const { usable } = useModels()
  const [preview,setPreview] = useState<{token:string,prompt:string,destination:string,input:number,limit:number,cost:number,currency:string}>()
  const [entries, setEntries] = useState<Entry[]>([])
  const [entry, setEntry] = useState('')
  const [sources, setSources] = useState<Source[]>([])
  const [id, setId] = useState('')
  const [chapter, setChapter] = useState(0)
  const [kind, setKind] = useState('节奏')
  const [titles,setTitles]=useState<Record<number,string>>({})
  const [reviewed,setReviewed]=useState(new Set<number>())
  const [filter,setFilter]=useState('')
  const [python, setPython] = useState(false)
  const [job, setJob] = useState('')
  const [result, setResult] = useState<any>()
  const [whole, setWhole] = useState(false)
  const [saved, setSaved] = useState(new Set<number>())
  const [dirty,setDirty] = useState(new Set<number>())
  const [saving, setSaving] = useState(false)
  const candidate = result?.results?.[chapter] || result
  const source = sources.find(s => s.id === id)
  const reviewId = source?.reviews[kind]?.token || ''
  const savedKinds = kinds.filter(k => source?.reviews[k])
  const titleFor=(i:number)=>titles[i]??((source?.chapters[i]||'')+' · '+kind)
  const title=titleFor(chapter)
  const states:string[]=result?.results?.map((part:any,i:number)=>chapterState(part,i,saved,reviewed))||[]
  const nextMatching=(state:string,skip?:Set<number>)=>{
    for(let offset=1;offset<states.length;offset++){
      const i=(chapter+offset)%states.length
      if(states[i]===state && !skip?.has(i))return i
    }
    return -1
  }
  const pending=nextMatching('待核对')
  const advanceReview=(stored?:Set<number>)=>{
    if(!filter)return
    const next=nextMatching(filter,stored)
    if(next<0)setFilter('')
    else setChapter(next)
  }
  const provider = usable.find(p => p.url+' · '+p.model === source?.grant.destination)
  const running = useRef('')
  const mounted = useRef(true)
  const cancelRunning = () => {
    if (running.current) api.CancelAnalysis(book,running.current).catch(() => {})
    running.current = ''
  }
  const stop = () => {
    if (whole && dirty.size && !window.confirm('还有 '+dirty.size+' 章的标题或核实标记未保存。结束后仅保留手动保存的进度和素材卡。确定继续吗？')) return false
    cancelRunning()
    discardReview()
    setJob('')
    setPreview(undefined)
    setResult(undefined)
    setSaved(new Set())
    setDirty(new Set())
    setReviewed(new Set())
    setTitles({})
    setFilter('')
    return true
  }
  useEffect(() => {
    if (!result?.results?.length || !source) return
    const review = {book,entry,source:id,revision:source.revision,run:result.id,kind,python,chapter,filter,titles,reviewed,saved,dirty}
    Object.assign(selection,{book,entry,source:id,review})
    running.current = ''
  },[result,source,book,entry,id,kind,python,chapter,filter,titles,reviewed,saved,dirty])
  useEffect(() => {
    mounted.current = true
    let stale=false
    setEntry('')
    setEntries([])
    setSources([])
    api.SearchCatalog(book,'',false).then(({entries}: {entries:Entry[]}) => {
      if(stale)return
      const ready=entries.filter(e=>e.availableCount>0)
      const selected=ready.find(e => selection.book===book&&e.id===selection.entry)?.id || ready[0]?.id || ''
      if(selection.resume && (selection.book!==book || selection.entry!==selected)) {
        selection.resume=undefined
        showToast('所选资料已不可用，请重新检查授权')
      }
      const review=selection.review
      if (review && (review.book!==book || review.entry!==selected || (selection.source && selection.source!==review.source))) discardReview()
      setEntries(ready)
      setEntry(selected)
    }).catch((e:any) => {if(!stale)showToast(String(e))})
    return () => { stale=true; mounted.current = false; selection.resume=undefined; cancelRunning() }
  },[book])
  useEffect(() => {
    if (!entry) return
    let stale = false
    setSources([])
    setChapter(0)
    api.GetCatalogEntry(book,entry).then(async (item:Entry) => {
      if (stale) return
      const available = item.sources.filter(s => s.available)
      const resume=selection.resume
      selection.resume=undefined
      if(resume) {
        const target=available.find(s=>s.id===selection.source)
        const type=kinds.find(k=>target?.reviews[k]?.token===resume.token)
        if(target && type) {
          setSources(available)
          setId(target.id)
          setKind(type)
          start(undefined,resume,target.id)
          return
        }
        showToast('进度或授权已变更，请重新选择')
      }
      const review = selection.review
      const preferred = review?.source || (selection.book===book && selection.entry===entry ? selection.source : '')
      const selected = available.find(s => s.id===preferred) || available[0]
      if (review) {
        let restored
        if (selected?.id===review.source && selected.revision===review.revision) {
          try { restored = await api.GetAnalysisRun(book,review.run) }
          catch (e) { if (!stale) showToast(String(e)) }
        }
        if (stale) return
        if (restored?.status==='completed' && restored.results?.length===selected?.chapters.length) {
          setWhole(true)
          setKind(review.kind)
          setPython(review.python)
          setChapter(review.chapter)
          setFilter(review.filter)
          setTitles(review.titles)
          setReviewed(review.reviewed)
          setSaved(review.saved)
          setDirty(review.dirty)
          setResult(restored)
        } else discardReview()
      }
      setSources(available)
      setId(selected?.id || '')
    }).catch((e:any) => showToast(String(e)))
    return () => { stale = true }
  },[book,entry])
  const prepare = async () => {
    setJob('pending')
    try {
      const v = await api.PreviewModelAnalysis(book,id,source.revision,chapter,kind,provider.id)
      if (mounted.current) setPreview(v)
    } catch(e) { showToast(String(e)) }
    finally { setJob('') }
  }
  const start = async (token?:string, resume?:Resume, sourceId=id) => {
    if (!stop()) return
    if (resume) { setWhole(true); setChapter(0) }
    setJob('pending')
    try {
      const run = resume ? await api.ResumeReview(book,sourceId,resume.token)
        : token ? await api.StartModelAnalysis(book,token)
        : await api.StartAnalysis(book,id,whole ? -1 : chapter,kind,python && kind === '节奏')
      if (!mounted.current) { await api.CancelAnalysis(book,run); return }
      running.current = run
      setJob(run)
      while (running.current === run) {
        const res = await api.GetAnalysisRun(book,run)
        if (running.current !== run) return
        setResult(res)
        if (res.status !== 'running') {
          const d=res.review
          if (d) {
            const reviewed=new Set<number>(d.reviewed)
            const saved=new Set<number>(d.saved)
            const requested=resume?.filter
            const first=requested ? res.results.findIndex((part:any,i:number)=>chapterState(part,i,saved,reviewed)===requested) : -1
            setKind(d.kind)
            setPython(d.python)
            setChapter(first>=0?first:d.chapter)
            setFilter(requested ? (first>=0?requested:'') : d.filter)
            setTitles(d.titles)
            setReviewed(reviewed)
            setSaved(saved)
            const notices=[]
            if (requested && first<0) notices.push('重算后没有「'+requested+'」章节，已显示全部章节')
            if (d.changed) notices.push(d.changed+' 章分析结果有变，请重新核实')
            if (notices.length) showToast(notices.join('。'))
          }
          setJob('')
          return
        }
        await new Promise(resolve => setTimeout(resolve,200))
      }
    } catch(e) { if (mounted.current) { cancelRunning(); setJob(''); setResult(undefined); showToast(String(e)) } }
  }
  const checkpoint = (remove=false) => runTask(async () => {
    if (remove && !window.confirm('删除这份资料的「'+kind+'」核对进度？其他进度和素材卡会保留。')) return
    if (!remove && reviewId && !window.confirm('覆盖这份资料上次保存的「'+kind+'」核对进度？')) return
    setSaving(true)
    try {
      const reviews={...source.reviews}
      if (remove) {
        await api.DeleteReview(book,id,reviewId)
        delete reviews[kind]
      } else {
        const token=await api.SaveReview(book,result.id,reviewId,{chapter,filter,titles,reviewed:[...reviewed]})
        reviews[kind]={token,chapter,reviewed:reviewed.size,saved:saved.size,failed:states.filter(s=>s==='失败').length,updated:''}
        setDirty(new Set())
      }
      setSources(list=>list.map(s=>s.id===id?{...s,reviews}:s))
      showToast('「'+kind+'」核对进度已'+(remove?'删除':'保存，重开作品后可继续'))
    } finally { setSaving(false) }
  })
  const save = (numbers=[chapter]) => whole ? runTask(() => saveNotes(numbers)) : saveNotes(numbers)
  const saveNotes = async (numbers:number[]) => {
    setSaving(true)
    try {
      if (whole) {
        await api.SaveChapterNotes(book,result.id,numbers.map(i=>({chapter:i,title:titleFor(i)})))
        const stored=new Set([...saved,...numbers])
        setSaved(stored)
        setReviewed(new Set([...reviewed].filter(i=>!stored.has(i))))
        setDirty(new Set([...dirty].filter(i=>!stored.has(i))))
        if(numbers.includes(chapter))advanceReview(stored)
      } else await api.SaveNote(book,result.id,title)
      showToast('已保存 '+numbers.length+' 张素材卡')
      if (!whole) go('L05')
    } catch(e) { showToast(String(e)) }
    finally { setSaving(false) }
  }
  return <>
    <PageHead title="拆书分析" desc="默认在本地分析。模型拆书需单独授权，每次只发送一章。请核对证据后再保存素材卡。"
      actions={<><button className="btn" onClick={() => go('L01')}>管理书目与授权</button>
        <button className="btn" onClick={() => go('L05')}>我的素材卡</button></>} />
    {!!entries.length && <div className="row gap card">
      <select className="select grow" disabled={!!job||saving} value={entry} aria-label="书目" onChange={e => {if(stop())setEntry(e.target.value)}}>
        {entries.map(e => <option key={e.id} value={e.id}>{[e.title,e.author,e.edition].filter(Boolean).join(' · ')}</option>)}
      </select>
      {!!sources.length && <select className="select grow" disabled={!!job||saving} value={id} aria-label="资料来源" onChange={e => {if(stop()){setChapter(0);setId(e.target.value)}}}>
        {sources.map(s => <option key={s.id} value={s.id}>{s.name} · {s.chapters.length} 章{Object.keys(s.reviews).length>0?' · 有核对进度':''}</option>)}
      </select>}
    </div>}
    {!source ? <Empty title="暂无可分析的资料" desc="请在小说搜索中关联有权使用的文本，或为待授权的资料更新本地许可。" /> :
      <div className="grid mt" style={{gridTemplateColumns:'minmax(145px,25%) minmax(0,1fr)'}}>
        <div className="card side-list" style={{maxHeight:'60vh',overflow:'auto'}}>
          {!!states.length&&<select className="select" disabled={saving} aria-label="核对状态" value={filter} onChange={e=>{
            const value=e.target.value
            setFilter(value)
            if(value&&states[chapter]!==value)setChapter(states.indexOf(value))
          }}>
            <option value="">全部章节（{states.length}）</option>
            {['待核对','已核实','已保存','失败'].map(state=>{
              const count=states.filter(s=>s===state).length
              return <option key={state} value={state} disabled={!count}>{state}（{count}）</option>
            })}
          </select>}
          {source.chapters.map((ch,i) => (!filter||states[i]===filter)&&<button key={i} className={chapter === i ? 'on' : ''} disabled={!!job||saving} onClick={() => {
            if (!whole) stop()
            setChapter(i)
          }}>{ch}{states[i]&&states[i]!=='待核对'?'（'+states[i]+'）':''}</button>)}
        </div>
        <div className="card">
          <div className="row gap wrap">
            {kinds.map(k => <button key={k} className={'chip '+(kind===k?'on':'')} aria-pressed={kind===k} disabled={!!job||saving} onClick={() => {if(k!==kind&&stop())setKind(k)}}>{k}</button>)}
            <span className="grow"/>
            {job ? <button className="btn" disabled={job==='pending'} onClick={stop}>取消分析</button> : <>
              {!whole && source.grant.sendChapter && <button className="btn" disabled={!provider} onClick={prepare}>预览模型拆书</button>}
              <button className="btn primary" disabled={saving} onClick={() => start()}>本地分析</button>
            </>}
          </div>
          {!!savedKinds.length && !job && !states.length && <div className="row gap wrap callout info sm mt">
            <span className="grow">已保存{savedKinds.join('、')}的核对进度。{reviewId?'继续时会在本机重新分析「'+kind+'」。':'选择对应的分析类型即可继续。'}</span>
            {reviewId && <>
              <button className="btn sm primary" disabled={saving} onClick={()=>start(undefined,{token:reviewId})}>继续上次核对</button>
              <button className="btn sm" disabled={saving} onClick={()=>checkpoint(true)}>删除核对进度</button>
            </>}
          </div>}
          {!whole && (!source.grant.sendChapter || !provider) && <p className="sm mt muted">{source.grant.sendChapter ? '已授权的模型不可用，请检查通道与离线设置。' : '如需云端拆书，请在书目授权中指定模型并允许发送单章正文。'}</p>}
          <label className="check mt"><input type="checkbox" checked={whole} disabled={!!job||saving} onChange={e=>{if(stop())setWhole(e.target.checked)}}/>分析整书（共 {source.chapters.length} 章），逐章核实后保存</label>
          {kind === '节奏' && <label className="check mt"><input type="checkbox" checked={python} disabled={!!job||saving} onChange={e=>{if(stop())setPython(e.target.checked)}}/>使用系统 Python 分句，缺失时回退至标点统计</label>}
          {!!job && <p role="status" className="sm muted mt">{job==='pending'?'正在准备':'正在分析'} {source.chapters[whole ? result?.done || 0 : chapter]}…{whole && result && (' 已完成 '+result.done+' / '+result.total+' 章')}</p>}
          {!!states.length&&<>
            <p role="status" className="sm muted mt">整书已处理 {result.done} 章，失败 {states.filter(s=>s==='失败').length} 章，已保存 {saved.size} 张。切换页面可继续核对。关闭作品前请手动保存，每份资料按分析类型各保留一份进度，变更授权后清除。</p>
            <div className="row gap wrap mt">
              <button className="btn sm" disabled={saving||pending<0} onClick={()=>{if(filter!=='待核对')setFilter('');setChapter(pending)}}>下一待核对章</button>
              <button className="btn sm primary" disabled={saving||!reviewed.size} onClick={()=>save([...reviewed])}>保存已核实（{reviewed.size}）</button>
              <button className="btn sm" disabled={saving} onClick={()=>checkpoint()}>{reviewId?'更新核对进度':'保存核对进度'}</button>
              <button className="btn sm" disabled={saving} onClick={stop}>结束本轮核对</button>
            </div>
            <h4 className="mt" aria-live="polite">{source.chapters[chapter]} · {states[chapter]}</h4>
            {(filter==='待核对'||filter==='已核实')&&<p className="sm muted">核实、取消核实或保存本章后自动进入下一匹配章节，全部处理完后显示全部章节。</p>}
          </>}
          {candidate?.warning && <p role="status" className="callout warn mt">{candidate.warning}</p>}
          {candidate?.status === 'completed' && <>
            <p className="mt" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{candidate.body}</p>
            <p className="callout info sm mt" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{candidate.evidence}</p>
            <label className="label">素材卡标题<input className="input" aria-label="素材卡标题" value={title} maxLength={150} disabled={saving||saved.has(chapter)} onChange={e=>{
              setTitles({...titles,[chapter]:e.target.value})
              setDirty(new Set(dirty).add(chapter))
              if(reviewed.has(chapter)){const remaining=new Set(reviewed);remaining.delete(chapter);setReviewed(remaining);setFilter('')}
            }}/></label>
            <div className="row gap wrap mt">
              {whole&&!saved.has(chapter)&&<button className="btn" disabled={saving||!title.trim()} aria-pressed={reviewed.has(chapter)} onClick={()=>{
                const checked=new Set(reviewed)
                if(checked.has(chapter))checked.delete(chapter)
                else checked.add(chapter)
                setReviewed(checked)
                setDirty(new Set(dirty).add(chapter))
                advanceReview()
              }}>{reviewed.has(chapter)?'取消核实':'标为已核实'}</button>}
              <button className="btn primary" disabled={saving || !title.trim() || saved.has(chapter)} onClick={()=>save()}>{saved.has(chapter) ? '本章已保存' : '核实并保存素材卡'}</button>
            </div>
          </>}
        </div>
      </div>}
    {preview && <Modal width={720} title="确认单章模型拆书" onClose={() => setPreview(undefined)}
      footer={<><button className="btn" onClick={() => setPreview(undefined)}>取消</button>
        <button className="btn primary" disabled={!provider} onClick={() => start(preview.token)}>同意发送本章并分析</button></>}>
      <h4>{source.chapters[chapter]} · {kind}</h4>
      <p className="mt sm" style={{overflowWrap:'anywhere'}}>接收方　{provider?.name} · {preview.destination}</p>
      <p className="mt sm">预计输入 {preview.input} 词元，输出上限 {preview.limit} 词元。</p>
      <p className="callout warn mt sm">预计预留 {money(preview.cost,preview.currency)}。发送后可能计费，撤销授权无法收回已发内容。</p>
      <h4 className="mt">完整发送内容</h4>
      <div className="card sm mt" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{preview.prompt}</div>
    </Modal>}
  </>
}
