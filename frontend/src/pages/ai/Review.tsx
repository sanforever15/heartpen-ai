import { useEffect, useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Badge, Empty, Modal, PageHead } from '../../ui'
import { pre } from './messageStyle'

export function Candidates({ plot }: { plot: boolean }) {
  const { book, chapter, draft, setDraft, go, reload, flush, observer, showToast } = useApp()
  const [list, setList] = useState<any[]>([])
  const [selected, choose] = useState<number[]>([])
  const [ok, confirm] = useState(false)
  const [impact, setImpact] = useState<any>()
  const [scope, setScope] = useState('')
  const [busy, setBusy] = useState(false)
  const r = list.find(row => row.id === draft.review) || list[0]
  const title = plot ? '剧情推演' : '改稿审阅'
  const q = r?.request
  const stale = q?.version !== chapter.version
  const lines = r?.text.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '').split(/\r?\n/) || []
  const remaining = lines.map((_,i)=>i).filter(i=>!r.rejected?.includes(i))
  const repeated = new Set<number>(r?.repeated)
  const hasRepeats = !r?.applied && remaining.some(i => repeated.has(i))
  const selectedRepeats = selected.filter(i => repeated.has(i)).length
  const original = q?.selection?.text.split('\n') || []
  const editing = ['改写','润色'].includes(q?.task)
  const grouped = editing && lines.length !== original.length
  const visible = /[\p{L}\p{N}\p{P}\p{S}]/u
  const blank = (i:number) => editing && !grouped && !visible.test(lines[i]) && visible.test(original[i])
  const emptyContinuation = q?.task === '续写' && selected.length > 0 && !selected.some(i => visible.test(lines[i] ?? ''))
  const blocked = emptyContinuation || selected.some(blank)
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
  async function commit(undo = false, accepted = '') {
    setBusy(true)
    try {
      await flush()
      if (undo) await api.UndoChangeAt(book, impact.id, impact.version, impact.snapshot, impact.op)
      else {
        if (!accepted) {
          const changed = await api.PreviewChangeScope(book, r.id)
          if (changed) { setScope(changed); return }
        }
        await api.ApplyChangeAt(book, r.id, chapter.version, selected, crypto.randomUUID(), accepted)
      }
      setScope('')
      setImpact(undefined)
      await reload()
      load()
      choose([])
      confirm(false)
      showToast(plot ? '已追加到待审章纲' : undo ? '已创建反向修订' : '已创建采纳修订')
      if (plot) go('C04')
    } catch (e) {
      setScope('')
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
    {q.task === '续写' && chapter.outline && <details className="card mt" open>
      <summary>当前章纲{q.skipPlan ? ' · 生成时未引用规划' : ''}</summary>
      <p className="mt-sm" style={{...pre, maxHeight:150, overflow:'auto'}}>{chapter.outline}</p>
    </details>}
    {!plot && <div className="grid g2 mt">
      <section className="card"><h4>生成基线 · v{q.version}</h4><p style={pre}>{s?.text || '章末续写'}</p></section>
      <section className="card"><h4>当前稿 · v{chapter.version}</h4><div style={{ ...pre, maxHeight: 240, overflow: 'auto' }}>{current.map(b => b.text).join('\n')}</div></section>
    </div>}
    <section className="card mt">
      <div className="row sp"><h4>{plot ? '备选分支' : '候选稿'}</h4>
        {!plot && !r.applied && <button className="btn sm" onClick={() => choose(selected.length === remaining.length ? [] : remaining)}>全选 / 清空</button>}
      </div>
      {hasRepeats && <div className="callout warn row gap wrap mt-sm">
        <span className="grow">标记段落与生成时引用的前文整段相同，或有至少 8 字重合（含中间多一个字）。请核对后决定是否保留。</span>
        <button className="btn sm" disabled={busy} onClick={()=>choose(remaining.filter(i=>!repeated.has(i)))}>仅选未标记段落</button>
      </div>}
      {lines.map((text, i) => <label key={i} className="fact mt-sm" style={pre}>
        {repeated.has(i) && !r.rejected?.includes(i) && <Badge tone="amber">疑似重复</Badge>}
        <input type={plot ? 'radio' : 'checkbox'} disabled={!!r.applied || r.inOutline || r.rejected?.includes(i)} checked={selected.includes(i)} onChange={e => choose(plot ? [i] : e.target.checked ? [...selected, i] : selected.filter(n => n !== i))} />{r.rejected?.includes(i)?<del>已拒绝 · {text}</del>:blank(i)?'空白候选，无法覆盖原文':text}
      </label>)}
      {r.inOutline ? <Badge>已加入待审章纲</Badge> : r.applied ? <div className="row gap"><Badge>{r.undone ? '已撤销' : '已采纳'}</Badge>
        {!r.undone && <button className="btn" disabled={busy} onClick={previewUndo}>预览撤销</button>}
      </div> : <div className="row gap wrap">
        <button className="btn primary" disabled={busy || blocked || !selected.length || grouped && selected.length!==lines.length || stale && !ok} onClick={() => commit()}>{plot ? '加入待审章纲' : selectedRepeats ? '采纳所选段落（含 '+selectedRepeats+' 段疑似重复）' : '采纳所选段落'}</button>
        {blocked && <span role="status">{emptyContinuation ? '请至少选择一段含可见文字的续写稿。' : '请取消勾选空白候选，保留对应原文。'}</span>}
        {!grouped && <button className="btn" disabled={busy || !selected.length} onClick={()=>reject(selected)}>拒绝所选</button>}
        {grouped && <span className="sm muted">原文与候选段数不同，只能整组处理。</span>}
        <button className="btn" disabled={busy} onClick={()=>reject(remaining)}>拒绝整稿</button>
        <span className="sm muted">拒绝后，本轮及直接或间接引用它的回复都不再自动发送。</span>
      </div>}
    </section>
    {scope && <Modal title="请重新核对候选稿" onClose={() => setScope('')}
      footer={<><button className="btn" onClick={() => setScope('')}>返回核对</button>
        <button className="btn primary" disabled={busy} onClick={() => commit(false, scope)}>仍然采纳所选内容</button></>}>
      <p className="callout warn">相关规划、人物、设定或前情可能已有变化。{q.history && '引用的历史回复也可能已被拒绝、撤销或无法核对。'}请确认以下内容仍符合当前剧情。</p>
      <p style={pre}>{lines.filter((_, i) => selected.includes(i)).join('\n')}</p>
    </Modal>}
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
