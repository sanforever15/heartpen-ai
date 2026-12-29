import { useEffect, useRef, useState } from 'react'
import { useApp } from '../../store'
import { Empty, Modal, PageHead } from '../../ui'
import { api } from '../../desktop'
import { money, useModels } from '../models/useModels'
import { selection, type Source, type Entry } from './selection'

export function Analysis() {
  const { book, showToast, go } = useApp()
  const { usable } = useModels()
  const [preview,setPreview] = useState<{token:string,prompt:string,destination:string,input:number,limit:number,cost:number,currency:string}>()
  const [entries, setEntries] = useState<Entry[]>([])
  const [entry, setEntry] = useState('')
  const [sources, setSources] = useState<Source[]>([])
  const [id, setId] = useState('')
  const [chapter, setChapter] = useState(0)
  const [kind, setKind] = useState('节奏')
  const [title, setTitle] = useState('')
  const [python, setPython] = useState(false)
  const [job, setJob] = useState('')
  const [result, setResult] = useState<any>()
  const [whole, setWhole] = useState(false)
  const [saved, setSaved] = useState<number[]>([])
  const [saving, setSaving] = useState(false)
  const candidate = result?.results?.[chapter] || result
  const source = sources.find(s => s.id === id)
  const provider = usable.find(p => p.url+' · '+p.model === source?.grant.destination)
  const running = useRef('')
  const mounted = useRef(true)
  const stop = () => {
    if (running.current) api.CancelAnalysis(book,running.current).catch(() => {})
    running.current = ''
    setJob('')
    setPreview(undefined)
    setResult(undefined)
    setSaved([])
  }
  useEffect(() => {
    mounted.current = true
    let stale=false
    setEntry('')
    setEntries([])
    setSources([])
    api.SearchCatalog(book,'',false).then(({entries}: {entries:Entry[]}) => {
      if(stale)return
      const ready=entries.filter(e=>e.availableCount>0)
      setEntries(ready)
      setEntry(ready.find(e => selection.book===book&&e.id===selection.entry)?.id || ready[0]?.id || '')
    }).catch((e:any) => {if(!stale)showToast(String(e))})
    return () => { stale=true; mounted.current = false; stop() }
  },[book])
  useEffect(() => {
    if (!entry) return
    let stale = false
    setSources([])
    setChapter(0)
    api.GetCatalogEntry(book,entry).then((item:Entry) => {
      if (stale) return
      const available = item.sources.filter(s => s.available)
      setSources(available)
      setId(available.find(s => selection.book===book&&selection.entry===entry&&s.id===selection.source)?.id || available[0]?.id || '')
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
  const start = async (token?:string) => {
    stop()
    setJob('pending')
    try {
      const run = token ? await api.StartModelAnalysis(book,token) : await api.StartAnalysis(book,id,whole ? -1 : chapter,kind,python && kind === '节奏')
      if (!mounted.current) { await api.CancelAnalysis(book,run); return }
      running.current = run
      setJob(run)
      while (running.current === run) {
        const res = await api.GetAnalysisRun(book,run)
        if (running.current !== run) return
        setResult(res)
        if (res.status !== 'running') {
          setTitle((res.results?.[chapter] || res).chapter + ' · ' + kind)
          setJob('')
          return
        }
        await new Promise(resolve => setTimeout(resolve,200))
      }
    } catch(e) { stop(); showToast(String(e)) }
  }
  const save = async () => {
    setSaving(true)
    try {
      if (whole) {
        await api.SaveChapterNote(book,result.id,chapter,title)
        setSaved(items => [...items,chapter])
      } else await api.SaveNote(book,result.id,title)
      showToast('素材卡已保存')
      if (!whole) go('L05')
    } catch(e) { showToast(String(e)) }
    finally { setSaving(false) }
  }
  return <>
    <PageHead title="拆书分析" desc="默认在本地分析。模型拆书需单独授权，每次只发送一章。请核对证据后再保存素材卡。"
      actions={<><button className="btn" onClick={() => go('L01')}>管理书目与授权</button>
        <button className="btn" onClick={() => go('L05')}>我的素材卡</button></>} />
    {!!entries.length && <div className="row gap card">
      <select className="select grow" disabled={!!job} value={entry} aria-label="书目" onChange={e => {stop();setEntry(e.target.value)}}>
        {entries.map(e => <option key={e.id} value={e.id}>{[e.title,e.author,e.edition].filter(Boolean).join(' · ')}</option>)}
      </select>
      {!!sources.length && <select className="select grow" disabled={!!job} value={id} aria-label="资料来源" onChange={e => {stop();setChapter(0);setId(e.target.value)}}>
        {sources.map(s => <option key={s.id} value={s.id}>{s.name} · {s.chapters.length} 章</option>)}
      </select>}
    </div>}
    {!source ? <Empty title="暂无可分析的资料" desc="请在小说搜索中关联有权使用的文本，或为待授权的资料更新本地许可。" /> :
      <div className="grid mt" style={{gridTemplateColumns:'minmax(145px,25%) minmax(0,1fr)'}}>
        <div className="card side-list" style={{maxHeight:'60vh',overflow:'auto'}}>
          {source.chapters.map((ch,i) => <button key={i} className={chapter === i ? 'on' : ''} disabled={!!job} onClick={() => {
            if (whole) setTitle(ch+' · '+kind)
            else stop()
            setChapter(i)
          }}>{ch}{result?.results?.[i]?.status === 'failed' ? '（失败）' : saved.includes(i) ? '（已存）' : ''}</button>)}
        </div>
        <div className="card">
          <div className="row gap wrap">
            {['节奏','冲突','人物入场','视角','伏笔'].map(k => <button key={k} className={'chip '+(kind===k?'on':'')} disabled={!!job} onClick={() => {stop();setKind(k)}}>{k}</button>)}
            <span className="grow"/>
            {job ? <button className="btn" disabled={job==='pending'} onClick={stop}>取消分析</button> : <>
              {!whole && source.grant.sendChapter && <button className="btn" disabled={!provider} onClick={prepare}>预览模型拆书</button>}
              <button className="btn primary" onClick={() => start()}>本地分析</button>
            </>}
          </div>
          {!whole && (!source.grant.sendChapter || !provider) && <p className="sm mt muted">{source.grant.sendChapter ? '已授权的模型不可用，请检查通道与离线设置。' : '如需云端拆书，请在书目授权中指定模型并允许发送单章正文。'}</p>}
          <label className="check mt"><input type="checkbox" checked={whole} disabled={!!job} onChange={e=>{stop();setWhole(e.target.checked)}}/>分析整书（共 {source.chapters.length} 章），逐章核实后保存</label>
          {kind === '节奏' && <label className="check mt"><input type="checkbox" checked={python} disabled={!!job} onChange={e=>{stop();setPython(e.target.checked)}}/>使用系统 Python 分句，缺失时回退至标点统计</label>}
          {!!job && <p role="status" className="sm muted mt">{job==='pending'?'正在准备':'正在分析'} {source.chapters[whole ? result?.done || 0 : chapter]}…{whole && result && (' 已完成 '+result.done+' / '+result.total+' 章')}</p>}
          {result?.results && <p role="status" className="sm muted mt">整书已处理 {result.done} 章，失败 {result.results.filter((r:any)=>r.status==='failed').length} 章。点击左侧章节查看证据。切换任务会清除未保存的结果。</p>}
          {candidate?.warning && <p role="status" className="callout warn mt">{candidate.warning}</p>}
          {candidate?.status === 'completed' && <>
            <p className="mt" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{candidate.body}</p>
            <p className="callout info sm mt" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{candidate.evidence}</p>
            <label className="label">素材卡标题<input className="input" value={title} maxLength={150} onChange={e=>setTitle(e.target.value)}/></label>
            <button className="btn primary mt" disabled={saving || !title.trim() || saved.includes(chapter)} onClick={save}>{saved.includes(chapter) ? '本章已保存' : '核实并保存素材卡'}</button>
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
