import { useEffect, useState } from 'react'
import { api, instructionError } from '../../desktop'
import { useApp } from '../../store'
import { Badge, Empty, Modal, PageHead } from '../../ui'
import { pre } from './messageStyle'

type Match = { source:string, text:string, line:number }
type MergePreview = { id:string, version:number, selected:number[], start:number, end:number, lines:string[], entries:number, summaries:number, locked:number, snapshot:string, refreshed:boolean }
type Report = { id:string, outline:Match[], tasks:Match[], repeats:Match[], reminders:Match[], noReference:boolean, semantic:boolean, chapters:number, clipped:boolean }

export default function Candidates({ plot }: { plot: boolean }) {
  const { book, chapter, sections, draft, setDraft, fillInstruction, go, reload, flush, observer, showToast } = useApp()
  const [list, setList] = useState<any[]>([])
  const [selected, choose] = useState<number[]>([])
  const [confirmedVersion, confirm] = useState<number>()
  const [impact, setImpact] = useState<any>()
  const [merge, setMerge] = useState<MergePreview>()
  const [scope, setScope] = useState<{hash:string, id:string, version:number, selected:number[], snapshot?:string}>()
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<Report>()
  const [checking, setChecking] = useState(false)
  const [reuse, setReuse] = useState('')
  const [branch,setBranch] = useState<{task:string,text:string}>()
  const r = list.find(row => row.id === draft.review) || list[0]
  const title = plot ? '剧情推演' : '改稿审阅'
  const q = r?.request
  const stale = q?.version !== chapter.version
  const report = result && result.id === r?.id && !stale && !r.applied && observer === '作者' ? result : undefined
  const lines = r?.text.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '').split(/\r?\n/) || []
  const remaining = lines.map((_,i)=>i).filter(i=>!r.rejected?.includes(i))
  const repeated = new Set<number>(r?.repeated)
  report?.repeats.forEach(m => repeated.add(m.line))
  const hasRepeats = !r?.applied && remaining.some(i => repeated.has(i))
  const selectedRepeats = selected.filter(i => repeated.has(i)).length
  const original = q?.selection?.text.split('\n') || []
  const editing = ['改写','润色'].includes(q?.task)
  const grouped = editing && lines.length !== original.length
  const aligned = editing && !grouped
  const marked = new Set<number>(r?.applied ? r.accepted : selected)
  const visible = /[\p{L}\p{N}\p{P}\p{S}]/u
  const blank = (i:number) => aligned && !visible.test(lines[i]) && visible.test(original[i])
  const changes = aligned ? remaining.filter(i => lines[i] !== original[i] && visible.test(lines[i])) : []
  const emptyContinuation = q?.task === '续写' && selected.length > 0 && !selected.some(i => visible.test(lines[i] ?? ''))
  const blocked = emptyContinuation || selected.some(blank)
  const fail = e => showToast(String(e))
  function load() {
    api.ListCandidates(book, chapter.id).then(rows => setList(rows.filter(row =>
      row.request.observer === (observer || '作者') && (plot ? row.request.task === '剧情推演' : ['改写', '续写', '润色'].includes(row.request.task))
    ))).catch(fail)
  }
  useEffect(() => {setResult(undefined); load()}, [book, chapter.id, chapter.version, observer])
  const start = <button className="btn primary" onClick={() => { setDraft({ ...draft, task: plot ? '剧情推演' : editing ? q.task : '润色', model: '' }); go(plot ? 'A01' : 'C03') }}>{plot ? '推演新分支' : '去写作台选段'}</button>
  if (!r) return <Empty title={'本章暂无' + title + '结果'} action={start} />
  function fillBranch(task:string,text:string) {
    fillInstruction(task,text)
    go('A01')
  }
  function develop(task:string,direction:string) {
    const text=direction+'\n分支素材（仅供参考）'+JSON.stringify(lines[selected[0]])
    const error=instructionError(text)
    if(error)return showToast(error)
    if(draft.text)setBranch({task,text})
    else fillBranch(task,text)
  }
  async function checkContinuation() {
    setBusy(true)
    setChecking(true)
    setResult(undefined)
    try {
      await flush()
      const data = await api.CheckContinuation(book, r.id)
      setResult({...data, id:r.id})
    } catch (e) { fail(e) }
    finally { setBusy(false); setChecking(false) }
  }
  async function reject(indexes:number[]) {
    setBusy(true)
    try {
      await api.RejectCandidate(book,r.id,indexes)
      setResult(undefined)
      choose([]); confirm(undefined); load()
      showToast('已拒绝，原稿未改动')
    } catch (e) { fail(e) }
    finally { setBusy(false) }
  }
  async function previewCandidate(refreshed = false) {
    setBusy(true)
    try {
      await flush()
      const data = await api.PreviewCandidate(book, r.id, chapter.version, selected)
      setMerge({ ...data, id:r.id, version:chapter.version, selected, refreshed })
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
  async function commit(undo = false, accepted = '', snapshot?:string) {
    setBusy(true)
    try {
      await flush()
      if (undo) await api.UndoChangeAt(book, impact.id, impact.version, impact.snapshot, impact.op)
      else {
        if (!accepted) {
          const changed = await api.PreviewChangeScope(book, r.id)
          if (changed) { setScope({hash:changed, id:r.id, version:chapter.version, selected, snapshot}); return }
        }
        if (snapshot !== undefined) await api.ApplyPreviewedChange(book, r.id, chapter.version, selected, crypto.randomUUID(), accepted, snapshot)
        else await api.ApplyChangeAt(book, r.id, chapter.version, selected, crypto.randomUUID(), accepted)
      }
      setScope(undefined)
      setImpact(undefined)
      await reload()
      load()
      choose([])
      confirm(undefined)
      showToast(plot ? '已追加到待审章纲' : undo ? '已创建反向修订' : '已创建采纳修订')
      if (plot) go('C04')
    } catch (e) {
      setScope(undefined)
      if (String(e).includes('IMPACT_CHANGED')) {
        await previewCandidate(true)
        return
      }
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
  const anchored = first >= 0 && last >= first
  const showBaseline = !plot && (!aligned || stale)
  const current = showBaseline ? (anchored ? chapter.blocks.slice(first, last + 1) : chapter.blocks).map(b => b.text).join('\n') : ''
  const relocating = stale && !r.applied && !plot && !!s
  const offset = relocating && anchored && s.text ? current.indexOf(s.text) : -1
  const conflict = relocating && (offset < 0 || offset !== current.lastIndexOf(s.text) || last-first+1 !== original.length)
  const relocated = relocating && !conflict
  const invalid = busy || blocked || conflict || !selected.length || grouped && selected.length!==lines.length
  const sameText = aligned && selected.length>0 && selected.every(i=>lines[i]===original[i])
  const finalized = !plot && sections.some(s=>s.id===chapter.id && s.progress==='已定稿')
  const needsConfirmation = stale && confirmedVersion!==chapter.version
  const preview = merge?.id===r.id && merge.version===chapter.version && merge.selected===selected && !r.applied ? merge : undefined
  const unchanged = preview && preview.start===preview.end && !preview.lines.length
  const canReuse = editing && s && !r.applied && observer==='作者'
  const combined = branch ? branch.text+'\n'+draft.text : reuse===r.id ? draft.text+'\n'+q.text : ''
  const appendError = instructionError(combined)
  function retry(instruction:string) {
    const paragraphStart = first < 0 ? 0 : chapter.blocks.slice(0,first).reduce((n,b)=>n+b.text.length+1,0)
    const found = anchored && !conflict
    const from = stale ? offset : s.from
    go('C03',{retry:{version:chapter.version, task:q.task, instruction,
      offset:paragraphStart+(found ? from : 0), text:found ? s.text : ''}})
  }
  return <>
    <PageHead title={title} desc={plot ? '选择一个分支，加入待审章纲或带回对话继续创作。' : '逐段核对后生成新修订。候选稿不会自动写入事实。'} actions={<>
      {canReuse && <button className="btn" disabled={busy} onClick={()=>{
        if(q.text && draft.text && draft.text!==q.text)setReuse(r.id)
        else retry(q.text || draft.text || '')
      }}>{q.text?'沿用改稿指令':'沿用改稿任务'}</button>}
      {start}
    </>} />
    {branch && <Modal title={'用所选分支进行'+branch.task} onClose={()=>setBranch(undefined)}
      footer={<><button className="btn" onClick={()=>setBranch(undefined)}>取消</button>
        <button className="btn" onClick={()=>fillBranch(branch.task,branch.text)}>仅用分支</button>
        <button className="btn primary" disabled={!!appendError} onClick={()=>fillBranch(branch.task,combined)}>合并当前指令</button></>}>
      {appendError&&<p role="status" className="callout warn sm">无法合并。{appendError}</p>}
      <p className="sm muted">合并会把当前指令放在分支之后。仅用分支会替换当前指令。填入后可撤销，不会自动发送。</p>
      <h4 className="mt">分支指令</h4><p className="card mt-sm" style={pre}>{branch.text}</p>
      <h4 className="mt">当前未发送的指令</h4><p className="card mt-sm" style={pre}>{draft.text}</p>
    </Modal>}
    {canReuse && reuse===r.id && <Modal title={'沿用'+q.task+'指令'} onClose={()=>setReuse('')}
      footer={<><button className="btn" onClick={()=>setReuse('')}>取消</button>
        <button className="btn" onClick={()=>retry(q.text)}>替换当前指令</button>
        <button className="btn primary" disabled={!!appendError} onClick={()=>retry(combined)}>追加原指令</button></>}>
      {appendError&&<p role="status" className="callout warn sm">无法追加。{appendError}</p>}
      <h4>当前未发送的指令</h4><p className="card mt-sm" style={pre}>{draft.text}</p>
      <h4 className="mt">候选稿原指令</h4><p className="card mt-sm" style={pre}>{q.text}</p>
      <p className="sm muted mt">返回写作台后可继续编辑，不会自动发送。</p>
    </Modal>}
    <select className="select" disabled={busy} aria-label="候选记录" value={r.id} onChange={e => { setResult(undefined); setDraft({ ...draft, review: e.target.value }); choose([]); confirm(undefined) }}>
      {list.map(x => <option key={x.id} value={x.id}>{x.stamp} · {x.request.task} · {x.destination}</option>)}
    </select>
    {conflict ? <p className="callout warn mt" role="alert">无法唯一定位原选区，可能已改动、移除或出现重复。请回写作台重新选段生成。</p>
      : stale && !r.applied && !r.inOutline && <label className="callout warn mt">
        <input type="checkbox" checked={confirmedVersion === chapter.version} onChange={e => confirm(e.target.checked ? chapter.version : undefined)} />
        {relocating ? '正文已变化。我已核对下方高亮的原选区，同意按当前位置采纳。' : '正文已变化。我已核对当前稿，同意继续采纳。'}
      </label>}
    {q.task === '续写' && chapter.outline && <details className="card mt" open>
      <summary>当前章纲{q.skipPlan ? ' · 生成时未引用规划' : ''}</summary>
      <p className="mt-sm" style={{...pre, maxHeight:150, overflow:'auto'}}>{chapter.outline}</p>
    </details>}
    {q.task === '续写' && !r.applied && !stale && remaining.length>0 && <section className="card mt">
      <div className="row gap wrap">
        <h4 className="grow">续写一致性检查</h4>
        <button className="btn sm" disabled={busy} onClick={checkContinuation}>{checking?'正在本机检查…':report?'重新检查':'检查续写'}</button>
      </div>
      {!report ? <p className="sm muted mt-sm">本机核对人物行为与成长、事件因果、时间线和伏笔期限，并比对章纲、未完成任务、原选区或章末及最近五章有效作者摘要。</p> :
        <div aria-live="polite">
          {report.reminders.length ? <div className="callout warn mt-sm">
            {report.reminders.map((m,i)=><div key={i} className="row gap wrap mt-sm">
              <Badge tone="amber">{m.source}</Badge>
              <span className="grow">{m.text}</span>
              {m.line>=0 && <button className="btn sm" onClick={()=>document.getElementById('candidate-'+m.line)?.focus()}>定位第 {m.line+1} 段</button>}
            </div>)}
          </div> : <p className="sm mt-sm">根据已记录的人物、事件、时间标记和伏笔期限，未发现待核对项。</p>}
          {report.noReference ? <p className="sm muted mt-sm">暂无章纲或前文可供相似度比对。</p> : <>
          <p className="sm muted mt-sm">{report.semantic?'本地语义比对':'向量模型不可用，已用本地字词比对'} · 对照了 {report.chapters} 章前情。相似段落仅供核对，情节是否完成由你判断。</p>
          {report.clipped && <p className="callout warn sm">仅检查前 16 条章纲、前 16 条待办、每份前文前 8 句和候选前 64 句，每句最多 240 字。</p>}
          {report.outline.map((m,i)=><div key={i} className="row gap wrap mt-sm">
            {m.line<0 ? <Badge tone="amber">未找到对应段落</Badge> :
              <button className="btn sm" onClick={()=>document.getElementById('candidate-'+m.line)?.focus()}>查看第 {m.line+1} 段</button>}
            <span className="grow">{m.text}</span>
          </div>)}
          {!report.outline.length && <p className="sm muted mt-sm">尚未填写章纲。</p>}
          {report.tasks.length>0&&<>
            <h4 className="mt">章节待办</h4>
            <p className="sm muted">仅提示相关段落。请采纳后在大纲与目录中确认完成。</p>
            {report.tasks.map((m,i)=><div key={i} className="row gap wrap mt-sm">
              {m.line<0?<Badge tone="amber">尚未匹配</Badge>:<button className="btn sm" onClick={()=>document.getElementById('candidate-'+m.line)?.focus()}>任务对应第 {m.line+1} 段</button>}
              <span className="grow">{m.text}</span>
            </div>)}
          </>}
          {!report.repeats.length && !hasRepeats && <p className="sm mt-sm">已检查的段落中未发现明显重复。</p>}
          </>}
        </div>}
    </section>}
    {showBaseline && <div className="grid g2 mt">
      <section className="card"><h4>生成基线 · v{q.version}</h4><p style={pre}>{s?.text || '章末续写'}</p></section>
      <section className="card"><h4>当前稿 · v{chapter.version}{relocated && (first===last ? ' · 第 '+(first+1)+' 段' : ' · 第 '+(first+1)+' 至 '+(last+1)+' 段')}</h4>
        <div style={{ ...pre, maxHeight: 240, overflow: 'auto' }}>{relocated
          ? <>{current.slice(0,offset)}<mark style={{background:'var(--jade-soft)',color:'var(--jade)'}}>{s.text}</mark>{current.slice(offset+s.text.length)}</>
          : current}</div>
      </section>
    </div>}
    <section className="card mt">
      <div className="row gap wrap"><h4 className="grow">{plot ? '备选分支' : aligned ? '逐段对照' : '候选稿'}</h4>
        {!plot && !r.applied && <>
          <span className="sm" role="status">已选 {selected.length} / {remaining.length} 段</span>
          {aligned && <button className="btn sm" disabled={busy || !changes.length} onClick={()=>choose(changes)}>仅选改动段落</button>}
          <button className="btn sm" disabled={busy} onClick={() => choose(selected.length === remaining.length ? [] : remaining)}>全选 / 清空</button>
        </>}
        {!!r.applied && <span className="sm">{r.undone ? '已撤销' : '已采纳'} · {r.accepted ? '采纳时选中 '+marked.size+' / '+lines.length+' 段' : '旧记录未保存逐段采纳范围'}</span>}
      </div>
      {aligned && !r.applied && <p className="sm muted mt-sm">按生成时的选区逐段对照，未选段落保留原文。仅选改动时会跳过相同、空白和已拒绝的段落。</p>}
      {hasRepeats && <div className="callout warn row gap wrap mt-sm">
        <span className="grow">标记段落与前文有文字重合或内容相似。请核对后决定是否保留。</span>
        <button className="btn sm" disabled={busy} onClick={()=>choose(remaining.filter(i=>!repeated.has(i)))}>仅选未标记段落</button>
      </div>}
      {lines.map((text, i) => <label key={i} className="fact mt-sm" style={{...pre, background:marked.has(i) && !plot && !r.undone ? 'var(--jade-soft)' : undefined}}>
        {repeated.has(i) && !r.rejected?.includes(i) && <Badge tone="amber">疑似重复</Badge>}
        {(!r.applied || r.accepted) && <input id={'candidate-'+i} type={plot ? 'radio' : 'checkbox'} disabled={busy || !!r.applied || r.inOutline || r.rejected?.includes(i) || plot&&!visible.test(text)} checked={marked.has(i)} onChange={e => choose(plot ? [i] : e.target.checked ? [...selected, i] : selected.filter(n => n !== i))} />}
        <span className={aligned ? 'grow grid g2' : 'grow'}>
          {aligned && <span><b className="sm">第 {i+1} 段 · 选区原文</b><br/>{original[i] || '（空行）'}</span>}
          <span>
            {aligned && <><b className="sm">候选稿</b> {text===original[i] && <Badge>未改动</Badge>}<br/></>}
            {r.rejected?.includes(i)?<del>已拒绝 · {text}</del>:blank(i)?'空白候选，无法覆盖原文':text || '（空行）'}
            {report?.repeats.filter(m=>m.line===i).map(m=><span key={i} className="sm muted" style={{display:'block'}}>相似前文 · {m.source} 「{m.text}」</span>)}
          </span>
        </span>
      </label>)}
      {r.inOutline ? <Badge>已加入待审章纲</Badge> : r.applied ? <div className="row gap"><Badge>{r.undone ? '已撤销' : '已采纳'}</Badge>
        {!r.undone && <button className="btn" disabled={busy} onClick={previewUndo}>预览撤销</button>}
      </div> : <div className="row gap wrap">
        {!plot && <button className={finalized?'btn primary':'btn'} disabled={invalid} onClick={()=>previewCandidate()}>预览采纳结果</button>}
        {!finalized && <button className="btn primary" disabled={invalid || needsConfirmation || sameText} onClick={() => commit()}>{plot ? '加入待审章纲' : selectedRepeats ? '采纳所选段落（含 '+selectedRepeats+' 段疑似重复）' : '采纳所选段落'}</button>}
        {sameText && !conflict ? <span role="status">所选段落与原文相同，无需采纳。</span>
          : finalized && <span className="sm">本章已定稿，请预览后再确认采纳。</span>}
        {blocked && <span role="status">{emptyContinuation ? '请至少选择一段含可见文字的续写稿。' : '请取消勾选空白候选，保留对应原文。'}</span>}
        {plot&&observer==='作者'&&!q.refs?.length&&<>
          <button className="btn" disabled={invalid||stale} onClick={()=>develop('剧情推演','沿此分支推演三种后续，分别写出动机、代价和后果。')}>沿此分支推演</button>
          <button className="btn" disabled={invalid||stale} onClick={()=>develop('续写','沿所选分支续写小说正文，衔接已有情节，保持人物口吻和叙事视角。')}>沿此分支续写</button>
          <button className="btn" disabled={invalid||stale} onClick={()=>develop('大纲规划','把此分支展开为连续章节，逐章推进冲突。')}>展开为章节</button>
        </>}
        {!grouped && <button className="btn" disabled={busy || !selected.length} onClick={()=>reject(selected)}>拒绝所选</button>}
        {grouped && <span className="sm muted">原文与候选段数不同，只能整组处理。</span>}
        <button className="btn" disabled={busy} onClick={()=>reject(remaining)}>拒绝整稿</button>
        <span className="sm muted">拒绝后，本轮及直接或间接引用它的回复都不再自动发送。</span>
      </div>}
    </section>
    {preview && <Modal title="预览采纳结果" width={880} onClose={()=>setMerge(undefined)}
      footer={<><button className="btn" onClick={()=>setMerge(undefined)}>返回选段</button>
        <button className="btn primary" disabled={invalid || needsConfirmation || unchanged || !preview.snapshot} onClick={()=>{setMerge(undefined);commit(false,'',preview.snapshot)}}>确认采纳</button></>}>
      <p className="sm">{chapter.title} · v{preview.version} · 已选 {selected.length} 段 · 尚未写入正文</p>
      {preview.refreshed && <p role="alert" className="callout warn mt-sm">选段或关联记忆已变化，未写入正文。预览已刷新，请重新核对。</p>}
      {needsConfirmation && <p className="callout warn mt-sm">请先返回选段，核对并确认当前稿。</p>}
      {selectedRepeats>0 && <p className="callout warn mt-sm">选中了 {selectedRepeats} 段疑似重复内容，请核对。</p>}
      {unchanged ? <p className="callout info mt">所选内容与当前稿相同，无需采纳。</p> : <>
        {(finalized || preview.entries>0 || preview.summaries>0) && <p className="callout warn mt-sm">
          {finalized && '本章已定稿，采纳后需要重新定稿。'}
          {q.observer==='作者' && preview.entries+preview.summaries>0 && '采纳后将有 '+preview.entries+' 条关联记录和 '+preview.summaries+' 份摘要标为过期，请重新核对。'}
          {preview.locked>0 && '其中 '+preview.locked+' 份摘要已锁定，原文会保留。'}
        </p>}
        <p className="mt">{preview.start===preview.end ? '在第 '+preview.start+' 段后插入' : '从第 '+(preview.start+1)+' 段起'} · 显示改动范围及相邻段落</p>
        <div className="grid mt-sm" style={{gridTemplateColumns:'repeat(auto-fit, minmax(min(100%, 280px), 1fr))'}}>
          <section className="card"><h4>当前稿</h4>
            <p className="mt-sm" style={pre}>{chapter.blocks.slice(Math.max(0,preview.start-1),preview.end+1).map(b=>b.text).join('\n')}</p>
          </section>
          <section className="card"><h4 style={{color:'var(--jade)'}}>采纳后</h4>
            <div role="group" aria-label="采纳后正文" className="mt-sm" style={pre}>
              {preview.start>0 && chapter.blocks[preview.start-1].text}
              {preview.start>0 && preview.lines.length>0 && '\n'}
              <mark style={{background:'var(--jade-soft)',color:'var(--jade)'}}>{preview.lines.join('\n')}</mark>
              {preview.end<chapter.blocks.length && (preview.start+preview.lines.length>0 ? '\n' : '')+chapter.blocks[preview.end].text}
            </div>
          </section>
        </div>
      </>}
    </Modal>}
    {scope?.id===r.id && scope.version===chapter.version && scope.selected===selected && <Modal title="请重新核对候选稿" onClose={() => setScope(undefined)}
      footer={<><button className="btn" onClick={() => setScope(undefined)}>返回核对</button>
        <button className="btn primary" disabled={invalid || needsConfirmation} onClick={() => commit(false, scope.hash, scope.snapshot)}>仍然采纳所选内容</button></>}>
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
        {impact.locked>0 && <p className="callout warn mt-sm">其中 {impact.locked} 份摘要已锁定，撤销会将其标为过期并保留原文。</p>}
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
