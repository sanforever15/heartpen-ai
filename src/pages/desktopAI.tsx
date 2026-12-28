import { useEffect, useRef, useState } from 'react'
import { FileDiff, Plus, Send, Square } from 'lucide-react'
import { api } from '../desktop'
import { useApp } from '../store'
import { Badge, Drawer, Empty, Modal, PageHead } from '../ui'
import { noteRefs, setNoteRefs } from './desktopLibrary'
import { DesktopCosts, DesktopProviders, money, tasks, useModels } from './desktopAIProviders'

const pre = { whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' } as const
const memoryPage = { '前情摘要': 'M01', '一致性检查': 'M04' }

export function DesktopAI() {
  const { page, book, chapter, observer } = useApp()
  if (page === 'P04') return <DesktopCosts />
  if (page.startsWith('P')) return <DesktopProviders key={page} />
  if (!chapter) return <Empty title="请先打开章节" />
  const key = [book, chapter.id, observer, page].join('/')
  if (page === 'A04' || page === 'A05') return <Candidates key={key} plot={page === 'A05'} />
  return <Chat key={key} />
}

export function DesktopChatPanel() {
  const { book, chapter, observer } = useApp()
  return chapter && <Chat compact key={[book, chapter.id, observer].join('/')} />
}

function Chat({ compact = false }) {
  const { go, book, chapter, draft, setDraft, sel, flush, observer = '作者' } = useApp()
  const { defaults, usable } = useModels()
  const [threads, setThreads] = useState<any[]>([])
  const [messages, setMessages] = useState<any[]>([])
  const [preview, setPreview] = useState<any>()
  const [pair,compare] = useState<string[]>([])
  const [recall, setRecall] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [refs, setRefs] = useState(() => observer === '作者' ? noteRefs(book) : [])
  const [notes, setNotes] = useState<any[]>([])
  const scroll = useRef<HTMLDivElement>(null)
  const task = observer !== '作者' && draft.task !== '剧情推演' ? '构思' : draft.task || '构思'
  const model = draft.model || defaults[task] || ''
  const memory = memoryPage[task]
  const codex = usable.find(p=>p.id===model)?.channel==='codex'
  const canUse = usable.some(p => p.id === model)
  const scope = JSON.stringify([book, chapter.id, observer])
  const thread = (draft.threadScope === scope ? draft.thread : null) ?? threads[0]?.request.thread ?? ''
  const active = messages.find(r => r.status === 'running')
  const update = patch => setDraft({ ...draft, ...patch })
  const fail = e => setError(String(e))

  useEffect(() => {
    if (refs.length) api.SearchNotes(book, '').then(setNotes).catch(fail)
  }, [book])
  useEffect(() => {
    let live = true
    api.ListThreads(book).then(rows => {
      if (live) setThreads(rows.filter(r => r.request.observer === observer && r.request.chapterId === chapter.id))
    }).catch(fail)
    return () => { live = false }
  }, [book, observer, active?.id, messages.length])

  useEffect(() => {
    let live = true
    const visible = r => r.request.chapterId === chapter.id && r.request.observer === observer
    function sync(id: string) {
      api.GetRun(book, id).then(r => {
        if (live && visible(r)) setMessages(rows => rows.map(old => old.id === id && old.seq <= r.seq ? r : old))
      }).catch(fail)
    }
    const off = (window as any).runtime?.EventsOn('run:event', event => {
      if (event.projectId !== book || event.runId !== active?.id) return
      if (event.type !== 'delta') return sync(event.runId)
      setMessages(rows => rows.map(r => {
        if (r.id !== event.runId || r.status !== 'running' || r.seq >= event.seq) return r
        if (r.seq + 1 !== event.seq) return r
        return { ...r, seq: event.seq, text: r.text + event.payload.text }
      }))
    })
    const timer = active && window.setInterval(() => sync(active.id), 1200)
    if (!thread) setMessages([])
    else api.ReadThread(book, thread).then(rows => { if (live) setMessages(rows.filter(visible)) }).catch(fail)
    return () => { live = false; off?.(); clearInterval(timer) }
  }, [book, thread, active?.id])
  useEffect(() => { if (scroll.current) scroll.current.scrollTop = scroll.current.scrollHeight }, [messages])

  async function prepare() {
    setBusy(true)
    setError('')
    try {
      await flush()
      const current = await api.ReadChapter(book, chapter.id)
      const s = observer === '作者' && !memory ? sel : null
      const selection = s && {
        first: current.blocks[s.start]?.id, last: current.blocks[s.end]?.id,
        from: s.from ?? 0, to: s.to ?? current.blocks[s.end]?.text.length,
        text: s.text,
      }
      const result = await api.PreviewContext({
        projectId: book, chapterId: chapter.id, version: current.version, selection,
        text: draft.text || '', providerId: model, observer, refs:memory?[]:refs, task, thread,
        limit: Number(draft.limit || 2048), history: !!draft.history && !memory && !refs.length,
        recall: observer==='作者' && !memory ? recall.trim() : '',
        skipPlan: !!draft.skipPlan,
      })
      setPreview({ ...result, op: crypto.randomUUID() })
    } catch (e) { fail(e) }
    finally { setBusy(false) }
  }
  async function alternate(r) {
    setBusy(true)
    setError('')
    try {
      await flush()
      const result=await api.PreviewContext({...r.request, providerId:model, history:false, skipPlan:!!draft.skipPlan, recall:recall.trim()})
      setPreview({...result,op:crypto.randomUUID(),original:r.id})
    } catch(e){fail(e)}
    finally{setBusy(false)}
  }
  async function send() {
    setBusy(true)
    setError('')
    try {
      const id = await api.StartRun(preview.id, preview.token, preview.op)
      const r = await api.GetRun(book, id)
      if(preview.original)compare([preview.original,id])
      else {
        update({ thread: r.request.thread, threadScope: scope, text: '' })
        setRecall('')
      }
      setMessages(rows => [...rows.filter(x => x.id !== id), r])
      setPreview(null)
    } catch (e) { fail(e) }
    finally { setBusy(false) }
  }
  const warning = error && <div role="alert" className="callout bad">{error}</div>
  const panel = <aside className="chat-side" aria-label="随文对话" style={{ minWidth: 0 }}>
    {compact && <header><b>随文对话</b><button className="btn sm ghost" onClick={() => go('A01')}>展开 ↗</button></header>}
    <div className="thread" ref={scroll}>
      {!messages.length && <p className="sm muted">本章对话保存在作品中。每次仅发送预览列出的内容，历史消息不会自动外发。</p>}
      {messages.map(r => <div key={r.id} style={{ display: 'contents' }}>
        <div className="msg user" style={pre}>{r.request.task} · {r.request.text || '按选定任务生成'}</div>
        <div className="msg ai" style={pre}>
          <div className="xs muted">{r.destination}</div>
          {r.text}
          {r.status==='completed'&&!r.request.refs?.length&&!r.rejected?.length&&!r.undone&&!memoryPage[r.request.task]&&r.request.version===chapter.version&&canUse&&model!==r.request.providerId&&
            <div><button className="btn sm mt-sm" disabled={busy||!!active} onClick={()=>alternate(r)}>用当前模型重新预览同一指令</button></div>}
          {!!r.rejected?.length && <p className="sm muted">{r.status==='rejected'?'已拒绝整稿':'已拒绝 '+r.rejected.length+' 段'} · 此轮不再作为历史发送</p>}
          {r.status === 'running' && <span role="status"> 正在生成…</span>}
          {r.error && <p className="sm muted">{r.error}</p>}
          {r.status === 'completed' && r.request.task !== '构思' && <div className="mt-sm">
            <button className="btn sm" onClick={() => { update({ review: r.id,reviewTask:r.request.task }); go(memoryPage[r.request.task] || (r.request.task === '剧情推演' ? 'A05' : 'A04')) }}><FileDiff size={13} />{memoryPage[r.request.task]?'核对结果':r.request.task === '剧情推演' ? '查看分支' : '审阅候选稿'}</button>
          </div>}
        </div>
      </div>)}
    </div>
    <div className="compose">
      {!preview && warning}
      {observer==='作者' && !memory && <label className="check sm"><input type="checkbox" checked={!draft.skipPlan} onChange={e=>update({skipPlan:!e.target.checked})}/>引用总纲、卷纲、章纲和场景，空章续写时附上章定稿结尾</label>}
      {observer==='作者' && !memory && <label className="label">本轮引用前章原文（选填，最多 5 段）
        <input className="input" maxLength={64} value={recall} onChange={e=>setRecall(e.target.value)} placeholder="输入关键词，从此前已定稿章节摘录，发送前可预览" />
      </label>}
      {!usable.length && <div className="callout warn sm">暂无可用模型<button className="btn sm" onClick={() => go('P01')}>配置连接</button></div>}
      {memory && <p className="callout warn sm">预览将包含本章全文、可见设定与前章摘要。不会附加选区或素材卡。</p>}
      {!memory && !refs.length && <label className="check sm"><input type="checkbox" checked={!!draft.history} onChange={e=>update({history:e.target.checked})}/>携带本会话最近 6 轮（同版本、视角和模型，排除素材）</label>}
      {!memory && sel && observer === '作者' && <div className="excerpt">选区 · {sel.text.slice(0, 70)}</div>}
      {!memory && !!refs.length && <div className="tag-cloud">{refs.map(id => <button key={id} className="chip" onClick={() => {
        const next = refs.filter(x => x !== id)
        setNoteRefs(book, next)
        setRefs(next)
      }}>{notes.find(x => x.id === id)?.title || '移除引用'} ×</button>)}</div>}
      <div className="row gap-sm wrap">{tasks.filter(t => observer === '作者' || t === '构思' || t === '剧情推演').map(t =>
        <button className={'chip ' + (t === task ? 'on' : '')} key={t} onClick={() => update({ task: t, model: '' })}>{t}</button>)}</div>
      <textarea className="textarea" style={{ minHeight: 65 }} aria-label="对话指令" value={draft.text || ''} placeholder={['润色', '改写'].includes(task) ? '请先选中正文，可补充修改要求' : '输入指令，Ctrl + Enter 预览'} onChange={e => update({ text: e.target.value })} onKeyDown={e => {
        if (!e.nativeEvent.isComposing && e.ctrlKey && e.key === 'Enter' && canUse && !busy && !active) prepare()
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
        {active ? <button className="btn" onClick={() => api.CancelRun(book, active.id).catch(fail)}><Square size={13} />停止</button>
          : <button className="btn primary" disabled={busy || !canUse} onClick={prepare}><Send size={13} />预览并发送</button>}
      </div>
    </div>
    {pair.length===2&&pair.every(id=>messages.some(r=>r.id===id))&&<Drawer title="同一指令 · 模型对照" width={880} onClose={()=>compare([])}>
      <div className="grid g2">{pair.map(id=>{const r=messages.find(x=>x.id===id);return <section className="card" key={id}><h4 style={pre}>{r.destination}</h4><p style={pre}>{r.text||r.error||'生成中…'}</p></section>})}</div>
    </Drawer>}
    {preview && <Drawer title="发送前预览" width={540} onClose={() => !busy && setPreview(null)} sub={chapter.title + ' · v' + preview.request.version + ' · 5 分钟内有效'}
      footer={<><button className="btn" disabled={busy} onClick={() => setPreview(null)}>返回修改</button><button className="btn primary" disabled={busy} onClick={send}>确认发送</button></>}>
      {warning}
      <h4>接收方</h4><p style={pre}>{preview.destination}</p>
      {preview.original&&<p className="callout info">复用原指令与选区，按当前设定重建上下文。不会附带原模型回复或历史对话。</p>}
      <p className="sm mt">本轮携带 {preview.turns} 轮历史对话。历史内容仅作参考。</p>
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
  return <>
    <PageHead title="对话工作区" desc={chapter.title + ' · 与写作台共用当前会话'} actions={<button className="btn" onClick={() => go('C03')}>收回到写作台</button>} />
    <div className="chat-page">
      <aside className="sess">
        <button className="btn sm" onClick={() => update({ thread: '', threadScope: scope })}><Plus size={14} />新建会话</button>
        <div className="side-list mt">{threads.map(r => <button key={r.id} className={r.request.thread === thread ? 'on' : ''} onClick={() => update({ thread: r.request.thread, threadScope: scope })}>
          <span>{r.request.task} · {r.request.text.slice(0, 24)}<br /><span className="xs muted">{r.stamp}</span></span>
        </button>)}</div>
      </aside>
      {panel}
    </div>
  </>
}

function Candidates({ plot }: { plot: boolean }) {
  const { book, chapter, draft, setDraft, go, reload, flush, observer, showToast } = useApp()
  const [list, setList] = useState<any[]>([])
  const [selected, choose] = useState<number[]>([])
  const [ok, confirm] = useState(false)
  const [impact, setImpact] = useState<any>()
  const [busy, setBusy] = useState(false)
  const r = list.find(row => row.id === draft.review) || list[0]
  const title = plot ? '剧情推演' : '改稿审阅'
  const q = r?.request
  const stale = q?.version !== chapter.version
  const lines = r?.text.trim().split(/\r?\n/) || []
  const remaining = lines.map((_,i)=>i).filter(i=>!r.rejected?.includes(i))
  const grouped = ['改写','润色'].includes(q?.task) && lines.length!==q?.selection?.text.split('\n').length
  const fail = e => showToast(String(e))
  function load() {
    api.ListCandidates(book, chapter.id).then(rows => setList(rows.filter(row =>
      row.request.observer === (observer || '作者') && (plot ? row.request.task === '剧情推演' : ['改写', '续写', '润色'].includes(row.request.task))
    ))).catch(fail)
  }
  useEffect(load, [book, chapter.id, chapter.version])
  const start = <button className="btn primary" onClick={() => { setDraft({ ...draft, task: plot ? '剧情推演' : '润色', model: '' }); go(plot ? 'A01' : 'C03') }}>{plot ? '推演新分支' : '去写作台选段'}</button>
  if (!r) return <Empty title={'本章暂无' + title + '结果'} action={start} />
  async function reject(indexes:number[]) {
    setBusy(true)
    try {
      await api.RejectCandidate(book,r.id,indexes)
      choose([]); confirm(false); load()
      showToast('已拒绝，原稿未改动')
    } catch (e) { fail(e) }
    finally { setBusy(false) }
  }
  async function previewUndo() {
    setBusy(true)
    try {
      await flush()
      setImpact({ ...await api.PreviewUndoChange(book, r.id), id: r.id, op: crypto.randomUUID() })
    } catch (e) { fail(e) }
    finally { setBusy(false) }
  }
  async function commit(undo = false) {
    setBusy(true)
    try {
      await flush()
      if (undo) await api.UndoChangeAt(book, impact.id, impact.version, impact.snapshot, impact.op)
      else await api.ApplyChange(book, r.id, chapter.version, selected, crypto.randomUUID())
      setImpact(undefined)
      await reload()
      load()
      choose([])
      confirm(false)
      showToast(plot ? '已追加到待审章纲' : undo ? '已创建反向修订' : '已创建采纳修订')
      if (plot) go('C04')
    } catch (e) {
      if (undo && String(e).includes('REV_CONFLICT')) {
        setImpact(undefined)
        await reload().catch(fail)
        await previewUndo()
      }
      fail(e)
    }
    finally { setBusy(false) }
  }
  const s = q.selection
  const first = chapter.blocks.findIndex(b => b.id === s?.first)
  const last = chapter.blocks.findIndex(b => b.id === s?.last)
  const current = first >= 0 && last >= first ? chapter.blocks.slice(first, last + 1) : chapter.blocks
  return <>
    <PageHead title={title} desc={plot ? '选择一个分支，仅追加到待审章纲。' : '逐段核对后生成新修订。候选稿不会自动写入事实。'} actions={start} />
    <select className="select" aria-label="候选记录" value={r.id} onChange={e => { setDraft({ ...draft, review: e.target.value }); choose([]); confirm(false) }}>
      {list.map(x => <option key={x.id} value={x.id}>{x.stamp} · {x.request.task} · {x.destination}</option>)}
    </select>
    {stale && !r.applied && <label className="callout warn mt"><input type="checkbox" checked={ok} onChange={e => confirm(e.target.checked)} />正文已变化。我已核对差异，同意在原段中重新定位唯一未变的选区。选区已改动时请重新生成。</label>}
    {!plot && <div className="grid g2 mt">
      <section className="card"><h4>生成基线 · v{q.version}</h4><p style={pre}>{s?.text || '章末续写'}</p></section>
      <section className="card"><h4>当前稿 · v{chapter.version}</h4><div style={{ ...pre, maxHeight: 240, overflow: 'auto' }}>{current.map(b => b.text).join('\n')}</div></section>
    </div>}
    <section className="card mt">
      <div className="row sp"><h4>{plot ? '备选分支' : '候选稿'}</h4>
        {!plot && !r.applied && <button className="btn sm" onClick={() => choose(selected.length === remaining.length ? [] : remaining)}>全选 / 清空</button>}
      </div>
      {lines.map((text, i) => <label key={i} className="fact mt-sm" style={pre}>
        <input type={plot ? 'radio' : 'checkbox'} disabled={!!r.applied || r.inOutline || r.rejected?.includes(i)} checked={selected.includes(i)} onChange={e => choose(plot ? [i] : e.target.checked ? [...selected, i] : selected.filter(n => n !== i))} />{r.rejected?.includes(i)?<del>已拒绝 · {text}</del>:text}
      </label>)}
      {r.inOutline ? <Badge>已加入待审章纲</Badge> : r.applied ? <div className="row gap"><Badge>{r.undone ? '已撤销' : '已采纳'}</Badge>
        {!r.undone && <button className="btn" disabled={busy} onClick={previewUndo}>预览撤销</button>}
      </div> : <div className="row gap wrap">
        <button className="btn primary" disabled={busy || !selected.length || grouped && selected.length!==lines.length || stale && !ok} onClick={() => commit()}>{plot ? '加入待审章纲' : '采纳所选段落'}</button>
        {!grouped && <button className="btn" disabled={busy || !selected.length} onClick={()=>reject(selected)}>拒绝所选</button>}
        {grouped && <span className="sm muted">原文与候选段数不同，只能整组处理。</span>}
        <button className="btn" disabled={busy} onClick={()=>reject(remaining)}>拒绝整稿</button>
        <span className="sm muted">拒绝后仅供查阅，此轮不再作为历史发送。</span>
      </div>}
    </section>
    {impact?.id === r.id && <Modal title={'撤销采纳 · 当前稿 v' + impact.version} onClose={() => setImpact(undefined)}
      footer={impact.conflict ? <button className="btn" onClick={() => go('C05')}>查看版本历史</button>
        : <button className="btn primary" disabled={busy || chapter.version !== impact.version} onClick={() => commit(true)}>确认撤销并保留历史</button>}>
      {impact.conflict ? <p role="alert" className="callout warn">{impact.conflict} 未修改正文。</p> : <>
        <p className="callout info">仅撤销以下改动，其余手稿保留。{!impact.changes?.length ? '采纳前后正文相同。' : q.observer === '作者'
          ? `若已定稿需重新定稿，${impact.entries} 条关联记录和 ${impact.summaries} 份摘要将标为过期。`
          : '若已定稿需重新定稿，关联记录和摘要将标为过期。'}</p>
        {chapter.version !== impact.version && <p role="alert">正文已变化，请重新预览。</p>}
        {impact.changes?.map(part => <div key={part.number} className="card mt-sm" style={pre}>
          <h4>当前稿第 {part.number} 段起 · {part.remove.length} 段</h4>
          <p>{part.remove.map(b => b.text).join('\n')}</p>
          <h4>{part.restore.length ? '恢复为 ' + part.restore.length + ' 段' : '删除以上新增段落'}</h4>
          <p>{part.restore.map(b => b.text).join('\n')}</p>
        </div>)}
      </>}
    </Modal>}
  </>
}
