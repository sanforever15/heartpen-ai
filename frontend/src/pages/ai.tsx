import { useEffect, useMemo, useRef, useState } from 'react'
import { Send, Square, Sparkles, X, Plus, FileDiff, AlertTriangle, Cloud, Cpu, ArrowRight, Undo2 } from 'lucide-react'
import { useApp } from '../store'
import { CANDIDATES, SESSIONS, CARDS } from '../data'
import { Badge, Drawer, Empty, PageHead, Tabs } from '../ui'

const TASKS = ['构思', '续写', '改写', '润色', '剧情推演']
const REF_OPTIONS = ['人物:沈砚', '人物:魏烬', '设定:凝潮术', '摘要:第 11 章前情', '素材卡:群像战斗的节奏切换']
let genTimer: any = null

const POLISH: [string, string][] = [['忽然', '倏然'], ['吱呀作响', '咿呀轻响'], ['轰然', '訇然'], ['足够了', '已然足够']]
const polish = (t: string) => POLISH.reduce((s, [a, b]) => s.replace(a, b), t)

const usableProviders = (providers: any[], offline: boolean) => providers.filter((p) => p.status === 'ok' && !(offline && p.kind === '云端'))

/* ---------- 共享会话核心 ---------- */
function Thread() {
  const { messages, go, setReview, generating } = useApp()
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => { ref.current?.scrollTo({ top: 1e6 }) }, [messages.length, generating])
  const { setDraft, draft } = useApp()
  return (
    <div className="thread" ref={ref}>
      {messages.length === 0 && (
        <div>
          <p className="muted sm" style={{ marginBottom: 10 }}>本书还没有对话。试试这些提问:</p>
          {['选中第 12 章最后 600 字,写两版雨战,一版正面决斗,一版借雨遁走', '陆遥迟迟不出现,有哪几种合理的出场方式?', '把这一段润色,保留事实和事件顺序'].map((s, i) => (
            <button key={s} className="sample" onClick={() => setDraft({ ...draft, task: ['改写', '构思', '润色'][i], text: s })}>{s}</button>))}
        </div>)}
      {messages.map((m: any) => (
        <div key={m.id} className={`msg ${m.role}`}>
          <div style={{ whiteSpace: 'pre-wrap' }}>{m.text}</div>
          {m.refs?.length > 0 && <div className="tag-cloud mt-sm">{m.refs.map((r: string) => <span className="chip" key={r}>{r}</span>)}</div>}
          {m.job && (
            <div className="cand">
              <div className="sm muted">候选稿 · {m.job.versions.length} 版 · 基于 {m.job.baseRev}</div>
              <button className="btn sm primary" style={{ marginTop: 6 }} onClick={() => { setReview(m.job); go('A04') }}><FileDiff size={13} />查看差异并审阅</button>
            </div>)}
          {m.goPlot && <button className="btn sm" style={{ marginTop: 8 }} onClick={() => go('A05')}>打开剧情推演 <ArrowRight size={12} /></button>}
        </div>))}
      {generating && (
        <div className="msg ai"><span className="row gap-sm"><span className="spin" style={{ display: 'inline-block' }}><Sparkles size={14} /></span> 正在生成…(可随时停止)</span></div>)}
    </div>
  )
}

function Composer({ compact }: { compact?: boolean }) {
  const a = useApp()
  const { draft, setDraft, sel, paras, providers, prefs, open, go, generating, setGenerating, setMessages, versions, showToast } = a
  const [refMenu, setRefMenu] = useState(false)
  const usable = usableProviders(providers, prefs.offline)
  const noModel = usable.length === 0
  const needSel = draft.task === '改写' || draft.task === '润色'
  const taskHint: Record<string, string> = { 构思: '构思只保留在会话里,不改正文。', 续写: '续写接在光标/选区之后,生成后进入审阅。', 改写: '改写仅限选区,事实变化会单独列出。', 润色: '润色默认保留事实与事件顺序。', 剧情推演: '将展示不同选择的代价与后续影响。' }

  const request = () => {
    if (generating) return
    if (draft.task === '剧情推演') { go('A05'); return }
    if (needSel && !sel) { showToast('请先在正文中选中要处理的段落(或点“选中末两段”)'); return }
    if (!draft.text.trim() && (draft.task === '构思')) { showToast('请先输入你的问题'); return }
    const n = paras.length
    const scope = sel ? [sel.start, sel.end] : [n - 1, n - 1]
    open('preview', { ...draft, scope, selText: sel?.text ?? '', baseRev: versions[0]?.id ?? 'r0', model: draft.model || usable[0]?.id })
  }
  return (
    <div className="compose">
      {noModel && (
        <div className="callout warn sm"><AlertTriangle size={14} /><div>{prefs.offline ? '纯离线模式下没有可用的本地模型通道。' : '还没有可用的模型。'}输入会保留。<button className="btn sm" style={{ marginLeft: 6 }} onClick={() => go('P01')}>去模型中心</button></div></div>)}
      {needSel || draft.task === '续写' ? (
        sel ? <div className="excerpt" title="选区摘录">选区 · 第 {sel.start + 1}–{sel.end + 1} 段:{sel.text.slice(0, 80)}…</div>
          : <div className="callout info sm">{draft.task === '续写' ? '未选区:将接在章节末尾。' : '没有选区。请在正文中拖选一段文字,或使用“选中末两段”。'}</div>
      ) : null}
      <div className="row gap-sm wrap">
        {TASKS.map((t) => <button key={t} className={`chip ${draft.task === t ? 'on' : ''}`} onClick={() => setDraft({ ...draft, task: t })}>{t}</button>)}
      </div>
      <div className="tag-cloud" aria-label="引用标签">
        {draft.refs.map((r: string) => <span className="chip" key={r}>{r}<button className="x" aria-label={`移除${r}`} onClick={() => setDraft({ ...draft, refs: draft.refs.filter((x: string) => x !== r) })}>×</button></span>)}
        <span style={{ position: 'relative' }}>
          <button className="chip" onClick={() => setRefMenu(!refMenu)}><Plus size={11} />引用</button>
          {refMenu && <div className="card" style={{ position: 'absolute', bottom: 28, left: 0, zIndex: 5, padding: 6, width: 220 }}>
            {REF_OPTIONS.filter((r) => !draft.refs.includes(r)).map((r) => <button key={r} className="btn ghost sm" style={{ width: '100%', justifyContent: 'flex-start' }} onClick={() => { setDraft({ ...draft, refs: [...draft.refs, r] }); setRefMenu(false) }}>{r}</button>)}
          </div>}
        </span>
      </div>
      <textarea className="textarea" style={{ minHeight: compact ? 64 : 80 }} placeholder={taskHint[draft.task] + ' Ctrl+Enter 发送'} value={draft.text}
        onChange={(e) => setDraft({ ...draft, text: e.target.value })}
        onKeyDown={(e) => { if (e.nativeEvent.isComposing) return; if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); request() } }} aria-label="输入框" />
      <div className="row sp gap-sm">
        <select className="select" style={{ width: 'auto', maxWidth: 160 }} value={draft.model || usable[0]?.id || ''} onChange={(e) => setDraft({ ...draft, model: e.target.value })} aria-label="模型" disabled={noModel}>
          {noModel ? <option>未配置</option> : usable.map((p: any) => <option key={p.id} value={p.id}>{p.name.replace(/(.*)/, '$1')}</option>)}
        </select>
        <div className="row gap-sm">
          {draft.task === '续写' && <label className="sm muted">目标 <input className="input" style={{ width: 62, padding: '3px 6px' }} value={draft.words} onChange={(e) => setDraft({ ...draft, words: Number(e.target.value) || 0 })} aria-label="目标字数" /> 字</label>}
          {generating
            ? <button className="btn" onClick={() => { clearTimeout(genTimer); setGenerating(null); setMessages((m: any[]) => [...m, { id: 'm' + Date.now(), role: 'ai', text: '已停止生成。已保留未完成稿:“货棚的木梁在风里吱呀作响。沈砚抬头,忽然想起……”(未写入正文)' }]) }}><Square size={13} />停止</button>
            : <button className="btn primary" onClick={request}><Send size={13} />预览并发送</button>}
        </div>
      </div>
    </div>
  )
}

export function ChatPanel({ onOpenFull }: { onOpenFull: () => void }) {
  return (
    <aside className="chat-side" aria-label="随文对话">
      <header><div><b style={{ fontFamily: 'var(--serif)' }}>随文对话</b><div className="xs muted">与 A01 共用同一会话</div></div><button className="btn sm ghost" onClick={onOpenFull}>展开 ↗</button></header>
      <Thread />
      <Composer compact />
    </aside>
  )
}

export function ChatPage() {
  const { go, providers, prefs } = useApp()
  const [active, setActive] = useState('s1')
  const none = usableProviders(providers, prefs.offline).length === 0
  return (
    <>
      <PageHead title="对话工作区" desc="与写作台右侧的随文对话是同一会话,输入草稿和生成进度在两处保持一致。"
        actions={<button className="btn" onClick={() => go('C03')}>收回到写作台</button>} />
      {none && <div className="callout warn" style={{ marginBottom: 12 }}><AlertTriangle size={15} /><div>尚未配置可用模型。你的提问与引用不会被清空,配置后可直接发送。<button className="btn sm" style={{ marginLeft: 8 }} onClick={() => go('P01')}>前往模型中心</button></div></div>}
      <div className="chat-page">
        <div className="sess">
          <button className="btn sm" style={{ width: '100%', marginBottom: 10 }}><Plus size={13} />新建会话</button>
          <div className="side-list">
            {SESSIONS.map((s) => <button key={s.id} className={active === s.id ? 'on' : ''} onClick={() => setActive(s.id)}><span>{s.title}<br /><span className="xs muted">{s.when}</span></span></button>)}
          </div>
        </div>
        <div className="chat-side" style={{ display: 'flex' }}><Thread /><Composer /></div>
      </div>
    </>
  )
}

/* ---------- A03 发送前预览 ---------- */
export function PreviewDrawer() {
  const a = useApp()
  const { ui, close, providers, prefs, budget, go, setMessages, setGenerating, setDraft, draft, paras, observer, versions } = a
  const job = ui.preview
  const [model, setModel] = useState(job.model)
  const [refs, setRefs] = useState<string[]>(job.refs)
  const usable = usableProviders(providers, prefs.offline)
  const pv = providers.find((p: any) => p.id === model)
  const scopeText = job.task === '续写' ? '' : (job.selText || paras.slice(job.scope[0], job.scope[1] + 1).join('\n'))
  const tokens = Math.round(scopeText.length * 1.4 + refs.length * 380 + 1400 + (job.task === '续写' ? job.words * 1.4 : 600))
  const cost = pv && pv.price != null ? (tokens / 1000) * pv.price : null
  const USED = 86.4
  const blocks: { msg: string; fix?: [string, () => void] }[] = []
  if (!pv) blocks.push({ msg: prefs.offline ? '纯离线模式下没有可用通道' : '没有可用模型', fix: ['去模型中心', () => { close('preview'); go('P01') }] })
  if (pv && cost == null && budget.hard) blocks.push({ msg: '该通道单价未知且已开启硬预算,无法估价,已阻止调用。', fix: ['去调整预算', () => { close('preview'); go('P04') }] })
  if (cost != null && USED + cost > budget.limit) blocks.push({ msg: `预计超出本月预算(已用 ¥${USED} + 预计 ¥${cost.toFixed(2)} > ¥${budget.limit})`, fix: ['去调整预算', () => { close('preview'); go('P04') }] })
  if (refs.some((r) => r.startsWith('素材卡:') && CARDS.find((c) => r.includes(c.title) && !c.valid))) blocks.push({ msg: '含有授权失效的素材卡,不能发送。请移除。' })
  const ok = blocks.length === 0

  const send = () => {
    close('preview')
    const id = Date.now()
    setMessages((m: any[]) => [...m, { id: 'u' + id, role: 'user', text: `[${job.task}] ${job.text || '(按选区直接处理)'}`, refs }])
    setDraft({ ...draft, text: '', model })
    setGenerating({ id })
    clearTimeout((window as any).__g)
    const n = paras.length
    const [s, e] = job.scope
    const jobBase = { scope: [s, e], baseRev: versions[0]?.id ?? 'r0' }
    const finish = () => {
      setGenerating(null)
      let msg: any
      if (job.task === '改写') {
        msg = { text: '已生成两版改写。选区之外的内容不会被改动;事实变化在审阅页单独列出,由你决定是否确认。', job: { ...jobBase, mode: 'replace', original: paras.slice(s, e + 1), versions: CANDIDATES, versionName: '改写采纳' } }
      } else if (job.task === '润色') {
        const original = paras.slice(s, e + 1)
        msg = { text: '已润色。默认保留事实与事件顺序,没有产生事实变化。', job: { ...jobBase, mode: 'replace', original, versionName: '润色采纳', versions: [{ key: 'P', name: '润色版', summary: '词句微调,事实不变', paras: original.map(polish), facts: [] }] } }
      } else if (job.task === '续写') {
        const end = job.selText ? e : n - 1
        msg = { text: `已按目标约 ${job.words} 字续写。续写接在第 ${end + 1} 段之后。`, job: { scope: [end, end], baseRev: jobBase.baseRev, mode: 'insert', original: [], versionName: '续写采纳', versions: [{ key: 'C', name: '续写版', summary: '承接上文,魏烬收刀', paras: ['魏烬收刀入鞘,雨水顺着刀脊一线滑落。“今夜到此为止。”他转身没入潮汐台的阴影,脚步声很快被雨声吞没。', '沈砚在原地站了许久,直到右手的寒意褪去,才发现掌心已被信物的棱角硌出了血痕。北门的方向,依旧没有人来。'], facts: [{ id: 'f-c1', text: '魏烬在雨夜主动收刀退走', kind: 'confirmed', reason: '正文明确描写' }] }] } }
      } else if (job.task === '构思') {
        msg = { text: '陆遥的出场可以有三种方式:\n1. 迟到一步——他在潮汐台旧码头被人缠住,赶到时雨战已结束,用沉默替代解释。\n2. 以另一种身份现身——蒙面替魏烬断后,让读者先于沈砚起疑。\n3. 不出场——只留下一枚信物,把悬念推到第 13 章。\n以上均只作为构思保留在会话里,不会改动正文或设定。' }
      } else msg = { text: '已记录。' }
      setMessages((m: any[]) => [...m, { id: 'a' + id, role: 'ai', ...msg }])
    }
    ;(window as any).__g = setTimeout(finish, 1700)
    genTimerBridge((window as any).__g)
  }
  return (
    <Drawer title="发送前预览" sub="确认数据去向、引用范围与费用后才会发出" onClose={() => close('preview')} width={440}
      footer={<><button className="btn" onClick={() => close('preview')}>取消</button><button className="btn primary" disabled={!ok} onClick={send}>确认发送</button></>}>
      <dl className="kv">
        <dt>任务</dt><dd><Badge tone="red">{job.task}</Badge> {job.text || '(无附加说明)'}</dd>
        <dt>模型与去向</dt>
        <dd>
          <select className="select" value={model} onChange={(e) => setModel(e.target.value)}>
            {usable.map((p: any) => <option key={p.id} value={p.id}>{p.name}({p.kind})</option>)}
            {usable.length === 0 && <option value="">无可用通道</option>}
          </select>
          {pv && <div className="sm muted mt-sm">{pv.kind === '云端' ? <><Cloud size={12} /> 将把以下内容发送到云端服务“{pv.name}”</> : <><Cpu size={12} /> 仅在本机处理</>}</div>}
        </dd>
        <dt>角色视角</dt><dd>{observer}{observer !== '作者' && '(仅发送该视角已知的事实)'}</dd>
        <dt>正文范围</dt><dd>第 12 章 · {job.task === '续写' ? '光标前文(近 1,200 字)' : `第 ${job.scope[0] + 1}–${job.scope[1] + 1} 段,${scopeText.replace(/\s/g, '').length} 字`}<div className="excerpt mt-sm">{scopeText ? scopeText.slice(0, 90) + '…' : '雨夜决斗前文…'}</div></dd>
        <dt>引用清单</dt>
        <dd>{refs.length === 0 ? <span className="muted">无附加引用</span> : <div className="tag-cloud">{refs.map((r) => <span key={r} className="chip">{r}<button className="x" aria-label={`取消引用${r}`} onClick={() => setRefs(refs.filter((x) => x !== r))}>×</button></span>)}</div>}</dd>
        <dt>预计用量</dt><dd>约 {tokens.toLocaleString()} tokens</dd>
        <dt>预计费用</dt><dd>{cost == null ? <b style={{ color: 'var(--accent)' }}>未知(通道未提供单价)</b> : <b>¥{cost.toFixed(2)}</b>}<div className="sm muted">本月预算 ¥{budget.limit}{budget.hard ? '(硬预算)' : ''} · 已用 ¥{USED}</div></dd>
      </dl>
      {blocks.map((b, i) => (
        <div key={i} className="callout bad mt"><AlertTriangle size={15} /><div>{b.msg}{b.fix && <button className="btn sm" style={{ marginLeft: 8 }} onClick={b.fix[1]}>{b.fix[0]}</button>}<div className="sm">也可以更换上方模型并重新估价。</div></div></div>))}
    </Drawer>
  )
}
function genTimerBridge(t: any) { genTimer = t }

/* ---------- A04 改稿审阅 ---------- */
export function ReviewPage() {
  const a = useApp()
  const { review, setReview, go, paras, versions, commitAdoption, lastCommit, undoCommit, rejected } = a
  const [vi, setVi] = useState(0)
  const [acc, setAcc] = useState<Record<string, boolean>>({})
  const [factOn, setFactOn] = useState<Record<string, boolean>>({})
  const [done, setDone] = useState(false)
  useEffect(() => { setAcc({}); setFactOn({}); setVi(0); setDone(false) }, [review])

  if (!review) return (
    <Empty title="没有待审阅的候选稿" desc={lastCommit ? '上一次采纳已写入章节。需要的话可以在这里撤销。' : '在写作台选中一段文字,通过“随文对话”生成候选稿后,会在这里逐段审阅。'}
      action={<div className="row gap">{lastCommit && <button className="btn" onClick={undoCommit}><Undo2 size={14} />撤销上次采纳</button>}<button className="btn primary" onClick={() => go('C03')}>回到写作台</button></div>} />)

  const v = review.versions[vi]
  const [s, e] = review.scope
  const currentSlice = review.mode === 'insert' ? [] : paras.slice(s, e + 1)
  const changed = JSON.stringify(currentSlice) !== JSON.stringify(review.original)
  const curRev = versions[0]?.id
  const pOn = (i: number) => acc[`${vi}-${i}`] ?? true
  const fOn = (f: any) => factOn[f.id] ?? (f.kind === 'confirmed')
  const accepted = v.paras.filter((_: string, i: number) => pOn(i))
  const okFacts = v.facts.filter((f: any) => fOn(f))
  const badFacts = v.facts.filter((f: any) => !fOn(f))

  return (
    <>
      <PageHead title="改稿审阅" desc="正文变更与事实变更分开勾选。越界修改不可采纳,确认前可随时放弃。"
        actions={<><span className="sm muted">发起于 {review.baseRev} · 当前 {curRev}</span><button className="btn" onClick={() => go('C03')}>返回写作台</button></>} />
      {changed && (
        <div className="card" style={{ marginBottom: 14, borderColor: '#e0b5aa', background: '#fdf4f1' }}>
          <div className="row gap" style={{ marginBottom: 10 }}><AlertTriangle size={16} color="var(--accent)" /><b>正文在生成期间发生了变化,不能直接覆盖。</b><span className="muted sm">请对照三份稿件,再决定是否在当前稿上重建差异。</span></div>
          <div className="grid g3">
            {[['发起时原文(' + review.baseRev + ')', review.original], ['当前稿(' + curRev + ')', currentSlice], ['AI 候选稿', v.paras]].map(([t, ps]: any) => (
              <div key={t} className="diff-col"><h5>{t}</h5>{ps.map((p: string, i: number) => <div className="dp" key={i} style={{ fontSize: 13 }}>{p}</div>)}</div>))}
          </div>
          <button className="btn primary mt" onClick={() => setReview({ ...review, original: currentSlice, baseRev: curRev })}>基于当前稿重新比对</button>
        </div>)}
      {review.versions.length > 1 && <div style={{ marginBottom: 12 }}><Tabs items={review.versions.map((x: any, i: number) => [String(i), x.name])} value={String(vi)} onChange={(k) => setVi(Number(k))} /></div>}
      <p className="sm muted" style={{ marginBottom: 12 }}>修改理由:{v.summary}</p>
      <div className="grid g2">
        <div className="diff-col">
          <h5><span>原文(第 {s + 1}{e > s ? `–${e + 1}` : ''} 段)</span><Badge>只读</Badge></h5>
          {review.mode === 'insert' ? <div className="dp muted sm">续写将插入在第 {s + 1} 段之后,不改动原文。</div>
            : review.original.map((p: string, i: number) => <div key={i} className={`dp ${accepted.length ? 'del' : ''}`}>{p}</div>)}
        </div>
        <div className="diff-col">
          <h5><span>建议稿 · 逐段勾选</span><span>{accepted.length}/{v.paras.length} 段</span></h5>
          {v.paras.map((p: string, i: number) => (
            <label key={i} className={`dp pick ${pOn(i) ? 'add' : 'dim'}`}><input type="checkbox" checked={pOn(i)} onChange={() => setAcc({ ...acc, [`${vi}-${i}`]: !pOn(i) })} /><span>{p}</span></label>))}
        </div>
      </div>

      <h4 style={{ margin: '22px 0 4px' }}>事实变更</h4>
      <p className="sm muted" style={{ marginBottom: 10 }}>勾选的事实会送入“定稿与事实确认”待审,不会直接改写人物档案或图谱。AI 推测默认不采纳。</p>
      {v.facts.length === 0 && <div className="callout ok">本次没有产生事实变化。</div>}
      {v.facts.map((f: any) => (
        <label key={f.id} className={`fact ${f.kind}`}>
          <input type="checkbox" checked={fOn(f)} onChange={() => setFactOn({ ...factOn, [f.id]: !fOn(f) })} style={{ accentColor: 'var(--accent)' }} />
          <div className="grow"><div>{f.text} {f.kind === 'inferred' ? <Badge tone="amber">AI 推测 · 缺少正文证据</Badge> : <Badge tone="green">正文可证</Badge>}</div><div className="sm muted">{f.reason}</div></div>
        </label>))}

      <div className="row sp" style={{ marginTop: 18, position: 'sticky', bottom: -24, background: 'var(--paper)', padding: '12px 0', borderTop: '1px solid var(--line)' }}>
        <span className="muted sm">将写入 {accepted.length} 段正文 · 送审 {okFacts.length} 条事实 · 拒绝 {badFacts.length} 条</span>
        <div className="row gap">
          <button className="btn" onClick={() => { setReview(null); go('C03') }}>全部拒绝</button>
          <button className="btn primary" disabled={changed || done || (accepted.length === 0 && okFacts.length === 0)} onClick={() => { setDone(true); commitAdoption({ ...review, versionName: `${review.versionName}(${v.name})` }, accepted, okFacts, badFacts.filter((f: any) => f.kind === 'inferred')); go('C03') }}>确认写入章节</button>
        </div>
      </div>
      {rejected.length > 0 && <p className="sm muted mt">已拒绝的推断(不会进入人物档案):{rejected.map((r: any) => r.text).join(';')}</p>}
    </>
  )
}

/* ---------- A05 剧情推演 ---------- */
export function PlotPage() {
  const { showToast, go } = useApp()
  const [picked, setPicked] = useState<string | null>(null)
  const plans = [
    { k: 'save', name: '方案一 · 陆遥救人', motive: '陆遥舍弃与烬门的交易,赶到北门替沈砚挡下一刀。', cost: '失去烬门提供的药材,妹妹的病情恶化;被魏烬标记为叛徒。', after: '第 13 章“暗投烬门”需改写为“被迫周旋”,沈砚与陆遥的信任线缩短。', risk: '与已埋伏笔“黑铁令牌”冲突' },
    { k: 'retreat', name: '方案二 · 陆遥撤退', motive: '陆遥在北门前看见烬门布防,权衡后选择不现身。', cost: '沈砚独自承受雨战,右手寒伤加重。', after: '第 13 章按原计划推进;“迟到的人”成为第 16 章揭示的伏笔。', risk: '读者可能提前猜到陆遥立场' },
  ]
  return (
    <>
      <PageHead title="剧情推演" desc="比较不同选择的代价与后续影响。未选中的内容不会进入正式设定,也不会改变故事事实。" actions={<button className="btn" onClick={() => go('A01')}>返回对话</button>} />
      <div className="card" style={{ marginBottom: 14 }}>
        <div className="grid g2">
          <div><label className="label" style={{ marginTop: 0 }}>分歧点</label><input className="input" defaultValue="第 12 章子时,陆遥是赶到北门救人,还是选择撤退?" /></div>
          <div><label className="label" style={{ marginTop: 0 }}>约束</label><div className="tag-cloud"><span className="chip">不改变第 11 章誓言</span><span className="chip">魏烬不杀妇孺</span><span className="chip">第 13 章陆遥暗投烬门(作者已定)</span></div></div>
        </div>
      </div>
      <div className="grid g2">
        {plans.map((p) => (
          <div key={p.k} className="card" style={picked === p.k ? { borderColor: 'var(--accent)', boxShadow: '0 0 0 2px var(--accent-soft)' } : {}}>
            <div className="row sp"><h4>{p.name}</h4>{picked === p.k && <Badge tone="red">已选中</Badge>}</div>
            <dl className="kv" style={{ gridTemplateColumns: '70px 1fr' }}><dt>人物动机</dt><dd>{p.motive}</dd><dt>代价</dt><dd>{p.cost}</dd><dt>后续影响</dt><dd>{p.after}</dd><dt>风险</dt><dd><Badge tone="amber">{p.risk}</Badge></dd></dl>
            <button className="btn primary sm mt" onClick={() => { setPicked(p.k); showToast('已转为大纲中的待审计划,另一方案仍保留在会话') }}>选此方案,转为章纲</button>
          </div>))}
      </div>
      {picked && <div className="callout ok mt"><div>已在“大纲与目录”第 12–13 章生成<b>待审计划</b>(可编辑),未定稿前不改变故事事实。<button className="btn sm" style={{ marginLeft: 8 }} onClick={() => go('C04')}>查看大纲</button></div></div>}
    </>
  )
}
