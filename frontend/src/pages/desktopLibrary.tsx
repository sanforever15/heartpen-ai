import { useEffect, useRef, useState } from 'react'
import { FileUp, Search, Star, WifiOff } from 'lucide-react'
import { useApp } from '../store'
import { Badge, Confirm, Drawer, Empty, Modal, PageHead } from '../ui'
import { api } from '../desktop'
import { money, useModels } from './desktopAIProviders'

const refs = new Map<string, string[]>()
export function noteRefs(book: string) { return refs.get(book) || [] }
export function setNoteRefs(book: string, ids: string[]) { refs.set(book, ids) }

let selection = {book: '', entry: '', source: ''}
const blank = {title: '', author: '', edition: '', origin: '本地书单', star: true}
const grant = {holder: '', basis: '', local: false, destination: '', sendChapter: false, expires: '', training: false, export: false}
type Source = { id: string, name: string, grant: typeof grant, available: boolean, revoked: string, chapters: string[], revision: string, notes: number }
type Entry = typeof blank & {id: string, sources: Source[]}
type Note = {id: string, title: string, evidence: string, body: string}

export function DesktopLibrary() {
  const { page, book } = useApp()
  if (!book) return <Empty title="请先打开一部作品" desc="书单、授权和素材卡按作品独立保存。" />
  return page === 'L05' ? <Cards key={book} /> : page === 'L04' ? <Analysis key={book} /> : <Catalog key={book} />
}

function Catalog() {
  const { book, go, prefs, showToast } = useApp()
  const [q, query] = useState('')
  const [list, setList] = useState<Entry[]>([])
  const [detail, setDetail] = useState<Entry>()
  const [draft, setDraft] = useState<typeof blank>()
  const [edit, setEdit] = useState<Source | null>()
  const [revoke, setRevoke] = useState<Source & {token:string}>()
  const [training, setTraining] = useState<{source:Source,count:number,sample:string}>()
  const [warning, warn] = useState('')
  const [busy, setBusy] = useState(false)
  const [stars, setStars] = useState(false)
  const request = useRef(0)
  const search = async (text: string, online = false) => {
    const n = ++request.current
    setBusy(true)
    try {
      const res = await api.SearchCatalog(book, text, online)
      if (n === request.current) { setList(res.entries); warn(res.warning) }
    } catch (e) { showToast(String(e)) }
    finally { if (n === request.current) setBusy(false) }
  }
  useEffect(() => {
    const n = ++request.current
    const timer = setTimeout(() => { if (n === request.current) search(q) }, 180)
    return () => clearTimeout(timer)
  }, [q, prefs.offline])
  const open = async (id: string) => {
    try { setDetail(await api.GetCatalogEntry(book, id)) } catch (e) { showToast(String(e)) }
  }
  const save = async (item: typeof blank, view = false) => {
    try {
      const id = await api.SaveBookmark(book, item)
      setDraft(undefined)
      if (view) { query(''); setStars(false); await open(id) }
      await search(view ? '' : q)
    } catch (e) { showToast(String(e)) }
  }
  const visible = list.filter(e => !stars || e.star)
  const prepareTraining = async (source:Source) => {
    try {
      const info = await api.PreviewTraining(book,source.id,source.revision)
      setTraining({source,...info})
    } catch (e) { showToast(String(e)) }
  }
  const exportTraining = async () => {
    setBusy(true)
    try {
      if (await api.ExportTraining(book,training.source.id,training.source.revision)) {
        setTraining(undefined)
        showToast('已将训练数据保存到本地')
      }
    } catch (e) { showToast(String(e)) }
    finally { setBusy(false) }
  }
  const close = () => setDetail(undefined)
  return <>
    <PageHead title="小说搜索" desc="本地书单优先。仅点击联网查询或站外搜索时发送检索词。"
      actions={<><button className="btn" onClick={() => go('L05')}>我的素材卡</button><button className="btn primary" onClick={() => setDraft({...blank, title:q})}>新建书目</button></>} />
    <div className="card col gap">
      <div className="row gap wrap">
        <Search size={16} />
        <input type="search" className="input grow" aria-label="本地检索词" placeholder="本地按书名、作者、版本、来源检索，用空格组合" value={q} onChange={e => query(e.target.value)} />
        <label className="check"><input type="checkbox" checked={stars} onChange={e => setStars(e.target.checked)} />仅收藏</label>
        <button className="btn" disabled={busy || prefs.offline || !q.trim()} onClick={() => {setStars(false); search(q, true)}}>联网查询中文维基文库、Open Library 和 Apple Books</button>
      </div>
      {prefs.offline ? <div className="row gap sm muted"><WifiOff size={14} />纯离线模式，仅查询本地书单</div> :
        <div className="row gap wrap sm muted">站外入口
          {['起点','番茄','晋江','Open Library'].map(site => <button key={site} className="btn sm" onClick={() => api.OpenCatalogSite(site,q).catch((e:any) => showToast(String(e)))}>{site}{site === '晋江' ? '首页' : '搜索'} ↗</button>)}
        </div>}
      {warning && <p role="status" className="callout warn sm">{warning}</p>}
    </div>
    {busy ? <p role="status" className="mt muted">正在查询书目…</p> : !visible.length ?
      <Empty title={q || stars ? '没有匹配的书目' : '本地书单还是空的'} desc="新建书目后，可关联你有权使用的 TXT 或 Markdown 文本。" /> :
      <table className="t mt"><thead><tr><th>书名</th><th>作者</th><th>版本</th><th>来源</th><th>操作</th></tr></thead>
        <tbody>{visible.map((e,i) => <tr key={e.id || i}>
          <td>{e.id ? <button className="btn ghost" onClick={() => open(e.id)}>{e.title}</button> : e.title}</td><td>{e.author || '未署名'}</td><td>{e.edition || '—'}</td>
          <td><Badge tone={e.origin === '本地书单' ? 'gray' : 'blue'}>{e.origin}</Badge></td>
          <td>{e.id ? <div className="row gap">
            <button className="btn sm" onClick={() => open(e.id)}>详情与授权</button>
            <button className="icon-btn" aria-label="收藏" aria-pressed={e.star} onClick={() => save({...e,star:!e.star})}><Star size={16} color="#a97a21" fill={e.star ? '#a97a21':'none'}/></button>
          </div> : <button className="btn sm" onClick={() => save({...e,star:true},true)}>收藏到本地</button>}</td>
        </tr>)}</tbody>
      </table>}
    {draft && <Modal title="新建书目" onClose={() => setDraft(undefined)}
      footer={<button className="btn primary" disabled={!draft.title.trim()} onClick={() => save(draft,true)}>保存并查看</button>}>
      {(['title','author','edition'] as const).map((field,i) => <label className="label" key={field}>{['书名','作者','版本或出版信息'][i]}
        <input className="input" maxLength={150} value={draft[field]} onChange={e => setDraft({...draft,[field]:e.target.value})}/></label>)}
    </Modal>}
    {detail && edit === undefined && !revoke && !training && <Drawer title={detail.title} sub={[detail.author,detail.edition,detail.origin].filter(Boolean).join(' · ')} onClose={close}
      footer={<button className="btn primary" onClick={() => setEdit(null)}><FileUp size={14}/>关联自有文本</button>}>
      {!detail.sources.length && <p className="callout info sm">目前仅有书目。关联已授权的文本后才可拆书。</p>}
      {detail.sources.map(s => <div key={s.id} className="card mt-sm">
        <h4>{s.name}</h4>
        <p className="sm muted mt-sm">{s.grant.holder} · {s.grant.basis}</p>
        {s.revoked ? <p className="sm mt-sm">已于 {s.revoked.slice(0,10)} 撤销</p> : <>
          <p className="sm mt-sm">{s.available ? `可分析 ${s.chapters.length} 章` : '本地许可不可用'} · {s.grant.expires || '长期'} · 素材卡 {s.notes} 张</p>
          <p className="sm muted mt-sm" style={{overflowWrap:'anywhere'}}>{s.grant.destination ? (s.grant.sendChapter ? '素材卡与单章正文 · ' : '仅素材卡与证据 · ')+s.grant.destination : '禁止外发'}</p>
          <div className="row gap wrap mt">
            <button className="btn sm primary" disabled={!s.available} onClick={() => {selection = {book,entry:detail.id,source:s.id}; go('L04')}}>拆书分析</button>
            {s.grant.training && <button className="btn sm" disabled={!s.available} onClick={() => prepareTraining(s)}>训练数据</button>}
            <button className="btn sm" onClick={() => setEdit(s)}>更新许可</button>
            <button className="btn sm" disabled={busy} onClick={async () => {
              setBusy(true)
              try { setRevoke({...s,...await api.PreviewRevokeGrant(book,s.id,s.revision)}) }
              catch(e){showToast(String(e))}
              finally{setBusy(false)}
            }}>撤销</button>
          </div>
        </>}
      </div>)}
    </Drawer>}
    {training && <Modal title="本地训练数据" onClose={() => setTraining(undefined)}
      footer={<><button className="btn" onClick={() => setTraining(undefined)}>关闭</button>
        <button className="btn primary" disabled={busy || !training.source.grant.export} onClick={exportTraining}>另存为 JSONL</button></>}>
      <h4>{training.source.name} · {training.count} 条样本</h4>
      <p className="sm mt">每个非空章节生成一条记录，text 字段仅含正文，段落以换行分隔。首条样本节选如下。</p>
      <p className="card mt sm" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{training.sample}</p>
      <p className="callout warn sm mt">{training.source.grant.export ? '导出的文件需自行保管，撤销授权后仍会保留。' : '当前许可仅允许本地处理，导出需另行授权。'}不会上传资料或启动模型训练。</p>
    </Modal>}
    {edit !== undefined && detail && <GrantEditor source={edit} entry={detail.id} close={() => setEdit(undefined)} saved={() => {setEdit(undefined);open(detail.id)}} />}
    {revoke && <Confirm title="撤销授权并清理资料" body={<>将删除「{revoke.name}」的本地正文和 {revoke.notes} 张相关素材卡，旧预览随即失效。原文件不受影响。已发出的内容无法撤回。请在两分钟内确认。</>} confirmText="撤销并删除" onClose={() => setRevoke(undefined)}
      onConfirm={async () => {try { await api.RevokeGrant(book,revoke.id,revoke.revision,revoke.token); await open(detail.id); showToast('授权已撤销') } catch(e) {showToast(String(e))}}} />}
  </>
}

function GrantEditor({entry,source,close,saved}:{entry:string,source:Source|null,close:()=>void,saved:()=>void}) {
  const {book,showToast} = useApp()
  const [g,set] = useState(source?.grant || grant)
  const [file,setFile] = useState<File>()
  const [providers,setProviders] = useState<string[]>([])
  const [busy,setBusy] = useState(false)
  useEffect(() => { api.ListProviders().then((items:any[]) => setProviders(items.map(p => p.url+' · '+p.model))).catch(() => showToast('未能读取模型，仍可本地分析')) },[])
  const save = async () => {
    setBusy(true)
    try {
      if (source) await api.UpdateGrant(book,source.id,source.revision,g)
      else {
        if (!file || file.size > 8*1024*1024 || !/\.(txt|md)$/i.test(file.name)) throw Error('请选择 8 MiB 以内的 TXT 或 Markdown 文件')
        const text = new TextDecoder('utf-8',{fatal:true}).decode(await file.arrayBuffer())
        await api.AttachSource(book,entry,file.name,text,g)
      }
      saved()
    } catch(e) { showToast(e instanceof TypeError ? '请检查文件是否为 UTF-8 文本' : String(e)) }
    finally {setBusy(false)}
  }
  return <Modal title={source ? '更新授权' : '资料导入与授权'} onClose={close}
    footer={<><button className="btn" onClick={close}>取消</button>
      <button className="btn primary" disabled={busy || !g.holder.trim() || !g.basis.trim() || (!source && (!file || !g.local))} onClick={save}>{source?'更新许可':'确认入库'}</button></>}>
    {source ? <b>{source.name}</b> : <label className="label">UTF-8 文本，最大 8 MiB，按“第一章”或 Markdown 标题切分
      <input className="input" type="file" accept=".txt,.md" onChange={e => setFile(e.target.files?.[0])}/></label>}
    <div className="grid g2">
      <label className="label">权利人<input className="input" maxLength={120} value={g.holder} onChange={e=>set({...g,holder:e.target.value})}/></label>
      <label className="label">授权截止日，留空为长期<input type="date" className="input" value={g.expires} onChange={e=>set({...g,expires:e.target.value})}/></label>
    </div>
    <label className="label">许可依据<input className="input" placeholder="自有原稿、书面授权或开放许可等" maxLength={300} value={g.basis} onChange={e=>set({...g,basis:e.target.value})}/></label>
    <label className="label">允许发送素材卡及证据的模型
      <select className="select" value={g.destination} onChange={e=>set({...g,destination:e.target.value,sendChapter:false})}>
        <option value="">禁止外发</option>
        {[...new Set([...providers,g.destination])].filter(Boolean).map(p=><option key={p}>{p}</option>)}
      </select>
    </label>
    <div className="col gap mt">
      <label className="check"><input type="checkbox" checked={g.local} onChange={e=>set({...g,local:e.target.checked})}/>允许本地分章、分析和检索</label>
      <label className="check"><input type="checkbox" disabled={!g.destination} checked={g.sendChapter} onChange={e=>set({...g,sendChapter:e.target.checked})}/>允许向上述模型发送单章正文拆书，每次预览确认</label>
      <label className="check"><input type="checkbox" checked={g.training} onChange={e=>set({...g,training:e.target.checked})}/>允许在本机整理训练数据，不启动训练</label>
      <label className="check"><input type="checkbox" checked={g.export} onChange={e=>set({...g,export:e.target.checked})}/>允许导出，另有训练许可时可另存训练数据</label>
      <p className="sm muted">导入文件仅保存在本作品的本地资料库中，不随作品备份或导出。撤销后将清理关联资料和素材卡。</p>
    </div>
  </Modal>
}

function Analysis() {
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
    api.SearchCatalog(book,'',false).then(({entries}: {entries:Entry[]}) => {
      setEntries(entries)
      setEntry(entries.find(e => e.id === selection.entry)?.id || entries[0]?.id || '')
    }).catch((e:any) => showToast(String(e)))
    return () => { mounted.current = false; stop() }
  },[])
  useEffect(() => {
    if (!entry) return
    let stale = false
    setSources([])
    setChapter(0)
    api.GetCatalogEntry(book,entry).then((item:Entry) => {
      if (stale) return
      const available = item.sources.filter(s => s.available)
      setSources(available)
      setId(available.find(s => s.id === selection.source)?.id || available[0]?.id || '')
    }).catch((e:any) => showToast(String(e)))
    return () => { stale = true }
  },[entry])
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
    {!source ? <Empty title="暂无可分析的资料" desc="选择其他书目，或在小说搜索中关联有权使用的文本。" /> :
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

function Cards() {
  const {book,go,showToast} = useApp()
  const [q,setQ] = useState('')
  const [cards,setCards] = useState<Note[]>([])
  const [picked,pick] = useState<string[]>([])
  const [mode,setMode] = useState('keyword')
  const [working,workingOn] = useState(false)
  const [notice,report] = useState('')
  useEffect(() => {
    let stale = false
    report('')
    setCards([])
    workingOn(true)
    const timer = setTimeout(() => {
      const search = mode==='vector'&&q.trim()?api.VectorNotes:mode==='keyword'?api.SearchNotes:api.RankNotes
      search(book,q).catch(e=>{
        if(stale)return []
        if(mode!=='vector')throw e
        report(String(e)+'，本次已切换为字词重排。')
        return api.RankNotes(book,q)
      }).then((items:Note[]) => { if (!stale) setCards(items) })
        .catch(e=>{if(!stale)showToast(String(e))}).finally(()=>{if(!stale)workingOn(false)})
    },mode==='vector'?650:150)
    return () => {clearTimeout(timer); stale = true}
  },[book,q,mode])
  const add = () => {
    const ids = [...new Set([...noteRefs(book),...picked])]
    if (ids.length > 20) return showToast('每次对话最多引用 20 张素材卡')
    setNoteRefs(book,ids)
    go('A01')
  }
  return <>
    <PageHead title="素材卡检索" desc="仅展示本地许可有效的素材。加入对话后，发送前将再次核验目的地与授权。"
      actions={<><button className="btn" onClick={()=>go('L04')}>拆书分析</button><button className="btn primary" disabled={!picked.length} onClick={add}>加入本次对话（{picked.length}）</button></>} />
    <input type="search" className="input" value={q} aria-label="搜索素材卡" placeholder="检索标题、分析方法或证据" onChange={e=>setQ(e.target.value)} />
    <div className="row gap mt-sm wrap">
      <select aria-label="检索方式" className="select" style={{width:180}} value={mode} onChange={e=>setMode(e.target.value)}>
        <option value="keyword">关键词</option><option value="terms">字词与近义词重排</option><option value="vector">中文向量模型 · BGE</option>
      </select>
      <span className="sm muted">{mode==='vector'?'仅本机计算，最多对 256 张候选卡排序，显示最相关的 20 张。':'只检索当前作品授权有效的素材卡。'}</span>
    </div>
    {notice&&<p role="status" className="callout warn mt">{notice}</p>}
    {working?<p role="status" className="muted mt">正在本机检索…</p>:!cards.length ? <Empty title="暂无匹配的素材卡" desc="在拆书分析中核实并保存素材卡后可在这里检索。" /> :
      <div className="grid ga mt">{cards.map(n => <div className="card" key={n.id} style={{overflowWrap:'anywhere'}}>
        <label className="check"><input type="checkbox" checked={picked.includes(n.id)} onChange={e=>pick(e.target.checked?[...picked,n.id]:picked.filter(id=>id!==n.id))}/><b>{n.title}</b></label>
        <p className="mt-sm">{n.body}</p>
        <p className="sm muted mt-sm" style={{whiteSpace:'pre-wrap'}}>{n.evidence}</p>
      </div>)}</div>}
  </>
}
