import { useMemo, useState } from 'react'
import { Plus, ZoomIn, ZoomOut, Search, AlertTriangle, List, Network } from 'lucide-react'
import { useApp } from '../../store'
import { NODES, CHARACTERS } from '../../data'
import { Badge, Drawer, Modal, PageHead } from '../../ui'

const LAYERS = ['人际', '势力', '背景', '技能克制']
const STROKE: Record<string, { c: string; d: string; w: number }> = {
  人际: { c: '#3f5d7a', d: '', w: 2 },
  势力: { c: '#3d6b5c', d: '7 4', w: 2 },
  背景: { c: '#a97a21', d: '2 4', w: 2.4 },
  技能克制: { c: '#a63a2b', d: '', w: 3 },
}
const nodeName = (id: string) => NODES.find((n) => n.id === id)!.name

function useVisible() {
  const { edges, graphF, observer, viewChapter } = useApp()
  const key = observer === '作者' ? 'author' : observer === '读者' ? 'reader' : 'shen'
  const vis = (e: any) => graphF.layers.includes(e.layer) && e.start <= viewChapter && (!e.known || viewChapter >= e.known[key])
  return edges.filter(vis)
}

function Filters({ list }: { list?: boolean }) {
  const { graphF, setGraphF, go, observer, viewChapter } = useApp()
  const toggle = (l: string) => setGraphF({ ...graphF, layers: graphF.layers.includes(l) ? graphF.layers.filter((x: string) => x !== l) : [...graphF.layers, l] })
  return (
    <div className="row gap wrap" style={{ marginBottom: 12 }}>
      <div className="row gap-sm">{LAYERS.map((l) => <button key={l} className={`chip ${graphF.layers.includes(l) ? 'on' : ''}`} aria-pressed={graphF.layers.includes(l)} onClick={() => toggle(l)}>{l}</button>)}</div>
      <div className="row" style={{ position: 'relative' }}><Search size={13} style={{ position: 'absolute', left: 9, color: 'var(--muted)' }} /><input className="input" style={{ paddingLeft: 28, width: 170 }} placeholder="搜索节点" value={graphF.q} onChange={(e) => setGraphF({ ...graphF, q: e.target.value })} aria-label="搜索节点" /></div>
      <span className="sm muted">第 {viewChapter} 章 · {observer}视角</span>
      <span className="grow" />
      {!list && <><button className="icon-btn" aria-label="缩小" onClick={() => setGraphF({ ...graphF, zoom: Math.max(0.6, graphF.zoom - 0.15) })}><ZoomOut size={16} /></button><button className="icon-btn" aria-label="放大" onClick={() => setGraphF({ ...graphF, zoom: Math.min(1.6, graphF.zoom + 0.15) })}><ZoomIn size={16} /></button></>}
      <button className="btn sm" onClick={() => go(list ? 'G01' : 'G04')}>{list ? <><Network size={13} />回到画布</> : <><List size={13} />切换为列表</>}</button>
    </div>
  )
}

export function GraphPage() {
  const { graphF, setGraphF, open, ui, observer } = useApp()
  const vis = useVisible()
  const used = new Set(vis.flatMap((e: any) => [e.from, e.to]))
  const nodes = NODES.filter((n) => used.has(n.id) || n.id === 'shen')
  const byId = (id: string) => NODES.find((n) => n.id === id)!
  const q = graphF.q.trim()
  const empty = vis.length === 0
  return (
    <>
      <PageHead title="关系图谱工作台" desc="人际、势力、背景、技能克制四个图层可叠加。顶部切换章节与观察者,隐藏的边与提示同步过滤。"
        actions={<button className="btn primary" onClick={() => open('relation', {})}><Plus size={14} />新增关系</button>} />
      <Filters />
      {observer !== '作者' && <div className="callout info sm" style={{ marginBottom: 10 }}>当前为“{observer}”视角,仅显示该视角此时已知的内容。</div>}
      {empty ? (
        <div className="card muted" style={{ textAlign: 'center', padding: 50 }}>当前筛选下没有关系。<div className="mt-sm"><button className="btn sm" onClick={() => setGraphF({ ...graphF, layers: LAYERS })}>显示全部图层</button> <button className="btn sm" onClick={() => open('relation', {})}>新建第一条关系</button></div></div>
      ) : (
        <div className="graph-box">
          <svg viewBox="0 0 700 420" role="img" aria-label="关系图谱画布">
            <defs>{Object.entries(STROKE).map(([k, s]) => <marker key={k} id={'ar' + k} viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 z" fill={s.c} /></marker>)}</defs>
            <g transform={`translate(${350 * (1 - graphF.zoom)} ${210 * (1 - graphF.zoom)}) scale(${graphF.zoom})`}>
              {vis.map((e: any) => {
                const a = byId(e.from), b = byId(e.to), s = STROKE[e.layer]
                const mx = (a.x + b.x) / 2, my = (a.y + b.y) / 2
                return (
                  <g key={e.id} className="gedge" onClick={() => open('edge', e.id)} tabIndex={0} role="button" aria-label={`${nodeName(e.from)} ${e.directed ? '指向' : '与'} ${nodeName(e.to)}:${e.label}`} onKeyDown={(ev) => ev.key === 'Enter' && open('edge', e.id)}>
                    <line x1={a.x} y1={a.y} x2={b.x} y2={b.y} stroke="transparent" strokeWidth="14" />
                    <line x1={a.x} y1={a.y} x2={b.x} y2={b.y} stroke={s.c} strokeWidth={s.w} strokeDasharray={s.d} markerEnd={e.directed ? `url(#ar${e.layer})` : undefined} />
                    <rect x={mx - e.label.length * 6.5 - 6} y={my - 10} width={e.label.length * 13 + 12} height="19" rx="9" fill="#fffdf8" stroke={s.c} strokeWidth=".8" />
                    <text x={mx} y={my + 4} textAnchor="middle" fontSize="11" fill="#3a3630">{e.label}</text>
                  </g>)
              })}
              {nodes.map((n) => {
                const hit = q && n.name.includes(q)
                const fill = n.type === '人物' ? '#3d6b5c' : n.type === '组织' ? '#3f5d7a' : n.type === '地点' ? '#a97a21' : '#a63a2b'
                return (
                  <g key={n.id} className="gnode" tabIndex={0} role="button" aria-label={`${n.type}:${n.name}`} onClick={() => open('node', n.id)} onKeyDown={(ev) => ev.key === 'Enter' && open('node', n.id)}>
                    {n.type === '人物' && <circle cx={n.x} cy={n.y} r="26" fill={fill} stroke={hit ? '#f0b429' : '#fff'} strokeWidth={hit ? 5 : 2.5} />}
                    {n.type === '组织' && <rect x={n.x - 30} y={n.y - 22} width="60" height="44" rx="6" fill={fill} stroke={hit ? '#f0b429' : '#fff'} strokeWidth={hit ? 5 : 2.5} />}
                    {n.type === '地点' && <polygon points={`${n.x},${n.y - 28} ${n.x + 32},${n.y} ${n.x},${n.y + 28} ${n.x - 32},${n.y}`} fill={fill} stroke={hit ? '#f0b429' : '#fff'} strokeWidth={hit ? 5 : 2.5} />}
                    {n.type === '技能' && <rect x={n.x - 34} y={n.y - 17} width="68" height="34" rx="17" fill={fill} stroke={hit ? '#f0b429' : '#fff'} strokeWidth={hit ? 5 : 2.5} />}
                    <text x={n.x} y={n.y + 4} textAnchor="middle" fontSize="13" fontWeight="700" fill="#fff" style={{ pointerEvents: 'none' }}>{n.name}</text>
                  </g>)
              })}
            </g>
          </svg>
          <div className="legend">
            <span>○ 人物</span><span>▭ 组织</span><span>◇ 地点</span><span>⬭ 技能</span>
            <span>—— 人际</span><span>- - 势力</span><span>··· 背景</span><span>━ 克制</span>
          </div>
        </div>)}
      {ui.edge && <EdgeDrawer />}{ui.node && <NodeDrawer />}{ui.relation && <RelationModal />}
    </>
  )
}

export function GraphList() {
  const { open, ui, graphF, setGraphF } = useApp()
  const vis = useVisible()
  return (
    <>
      <PageHead title="关系列表" desc="沿用画布的筛选。方向和类型都用文字表达,不依赖颜色。键盘可选择行查看详情。" />
      <Filters list />
      {vis.length === 0 ? <div className="card muted">没有匹配的关系。<button className="btn sm" onClick={() => setGraphF({ ...graphF, layers: LAYERS, q: '' })}>清除条件</button></div> : (
        <table className="t"><thead><tr><th>双方</th><th>关系</th><th>方向</th><th>图层</th><th>起始章</th><th>条件</th></tr></thead>
          <tbody>{vis.filter((e: any) => !graphF.q || nodeName(e.from).includes(graphF.q) || nodeName(e.to).includes(graphF.q)).map((e: any) => (
            <tr key={e.id} className="click" tabIndex={0} onClick={() => open('edge', e.id)} onKeyDown={(ev) => ev.key === 'Enter' && open('edge', e.id)}>
              <td><b>{nodeName(e.from)}</b> {e.directed ? '→' : '↔'} <b>{nodeName(e.to)}</b></td><td>{e.label}</td><td>{e.directed ? `单向:${nodeName(e.from)} 指向 ${nodeName(e.to)}` : '双向'}</td><td><Badge tone="blue">{e.layer}</Badge></td><td>第 {e.start} 章</td><td className="muted">{e.cond ?? '—'}</td></tr>))}</tbody></table>)}
      {ui.edge && <EdgeDrawer />}{ui.relation && <RelationModal />}
    </>
  )
}

/* G02 */
function EdgeDrawer() {
  const { ui, close, edges, open, observer, viewChapter } = useApp()
  const e = edges.find((x: any) => x.id === ui.edge)
  if (!e) return null
  return (
    <Drawer title={`${nodeName(e.from)} ${e.directed ? '→' : '↔'} ${nodeName(e.to)}`} sub={`${e.layer} · ${e.label}`} onClose={() => close('edge')}
      footer={<><button className="btn" onClick={() => { const id = e.id; close('edge'); open('relation', { edit: id }) }}>编辑关系</button><button className="btn primary" onClick={() => open('evidence', { title: e.label, ref: e.chapterRef, quote: e.evidence, chapter: e.start })}>查看原文证据</button></>}>
      <dl className="kv">
        <dt>方向</dt><dd>{e.directed ? `单向,由“${nodeName(e.from)}”指向“${nodeName(e.to)}”` : '双向'}</dd>
        <dt>有效区间</dt><dd>第 {e.start} 章起{e.known ? `(披露:作者第 ${e.known.author} 章 / 读者第 ${e.known.reader} 章 / 沈砚第 ${e.known.shen} 章)` : ''}</dd>
        <dt>条件</dt><dd>{e.cond ?? '无'}</dd>
        <dt>知情人</dt><dd>{e.known ? `作者、${viewChapter >= e.known.reader ? '读者、' : ''}${viewChapter >= e.known.shen ? '沈砚' : ''}` : '所有人'}</dd>
        <dt>证据摘要</dt><dd><div className="quote sm">{e.evidence}</div><span className="xs muted">{e.chapterRef}</span></dd>
      </dl>
      {e.layer === '技能克制' && <div className="callout info sm mt">仅在“雨天”条件成立时判定克制;晴天与天气未知时不判定胜负。</div>}
      <h5 style={{ margin: '16px 0 6px', fontFamily: 'var(--sans)' }}>相邻对象</h5>
      <div className="tag-cloud">{[e.from, e.to].map((id) => <button key={id} className="chip" onClick={() => { close('edge'); open('node', id) }}>{nodeName(id)}</button>)}</div>
    </Drawer>
  )
}

function NodeDrawer() {
  const { ui, close, open, go, setPerson } = useApp()
  const vis = useVisible()
  const n = NODES.find((x) => x.id === ui.node)!
  const mine = vis.filter((e: any) => e.from === n.id || e.to === n.id)
  const person = CHARACTERS.find((c) => c.id === n.id)
  return (
    <Drawer title={n.name} sub={`${n.type} · 一层邻居`} onClose={() => close('node')}
      footer={person ? <button className="btn primary" onClick={() => { setPerson(person.id); close('node'); go('H02') }}>打开人物档案</button> : <button className="btn" onClick={() => { close('node'); go('W01') }}>打开世界设定</button>}>
      {mine.length === 0 ? <p className="muted">当前视角下没有可见关系。</p> : mine.map((e: any) => (
        <button key={e.id} className="card hover" style={{ display: 'block', width: '100%', textAlign: 'left', marginBottom: 8, cursor: 'pointer' }} onClick={() => { close('node'); open('edge', e.id) }}>
          <b>{nodeName(e.from)}</b> {e.directed ? '→' : '↔'} <b>{nodeName(e.to)}</b> <Badge tone="blue">{e.layer}</Badge><div className="sm muted">{e.label}</div></button>))}
    </Drawer>
  )
}

/* G03 */
function RelationModal() {
  const { ui, close, edges, setEdges, showToast } = useApp()
  const editing = edges.find((e: any) => e.id === ui.relation?.edit)
  const [f, setF] = useState({ from: editing?.from ?? 'shen', to: editing?.to ?? 'lu', label: editing?.label ?? '', layer: editing?.layer ?? '人际', directed: editing?.directed ?? false, start: editing?.start ?? 12, cond: editing?.cond ?? '', src: editing?.chapterRef ?? '' })
  const err = useMemo(() => {
    if (f.from === f.to) return '起点和终点不能相同。'
    if (!f.label.trim()) return '请填写关系类型。'
    if (f.start < 1) return '有效区间无效:起始章不能小于 1。'
    const dup = edges.find((e: any) => e.id !== editing?.id && e.from === f.from && e.to === f.to && e.label === f.label)
    if (dup) return `重复关系:${nodeName(f.from)} 与 ${nodeName(f.to)} 已有“${f.label}”(${dup.chapterRef})。`
    if (f.label === '宿敌') { const c = edges.find((e: any) => e.id !== editing?.id && e.layer === '人际' && ((e.from === f.from && e.to === f.to) || (e.from === f.to && e.to === f.from)) && e.label === '同门挚友'); if (c) return `与已有关系“同门挚友”互斥(第 ${c.start} 章起,${c.chapterRef})。` }
    return ''
  }, [f, edges])
  const save = () => {
    const e = { id: editing?.id ?? 'e' + Date.now(), from: f.from, to: f.to, label: f.label, layer: f.layer, directed: f.directed, start: Number(f.start), cond: f.cond || undefined, evidence: '作者手动添加', chapterRef: f.src || '手动', known: editing?.known }
    setEdges(editing ? edges.map((x: any) => (x.id === e.id ? { ...x, ...e } : x)) : [...edges, e])
    close('relation'); showToast('关系已保存,人物、组织与图谱已刷新')
  }
  const sel = (k: 'from' | 'to') => <select className="select" value={(f as any)[k]} onChange={(e) => setF({ ...f, [k]: e.target.value })}>{NODES.map((n) => <option key={n.id} value={n.id}>{n.name}</option>)}</select>
  return (
    <Modal title={editing ? '修改关系' : '新增关系'} onClose={() => close('relation')} footer={<><button className="btn" onClick={() => close('relation')}>取消</button><button className="btn primary" disabled={!!err} onClick={save}>确认保存</button></>}>
      <div className="grid g2"><div><label className="label" style={{ marginTop: 0 }}>起点</label>{sel('from')}</div><div><label className="label" style={{ marginTop: 0 }}>终点</label>{sel('to')}</div></div>
      <div className="grid g2"><div><label className="label">关系类型</label><input className="input" value={f.label} onChange={(e) => setF({ ...f, label: e.target.value })} placeholder="例如:同门挚友 / 宿敌" /></div><div><label className="label">图层</label><select className="select" value={f.layer} onChange={(e) => setF({ ...f, layer: e.target.value })}>{LAYERS.map((l) => <option key={l}>{l}</option>)}</select></div></div>
      <div className="grid g2"><div><label className="label">方向</label><select className="select" value={f.directed ? 'd' : 'b'} onChange={(e) => setF({ ...f, directed: e.target.value === 'd' })}><option value="b">双向</option><option value="d">单向(起点 → 终点)</option></select></div><div><label className="label">起始章</label><input className="input" type="number" value={f.start} onChange={(e) => setF({ ...f, start: Number(e.target.value) })} /></div></div>
      <label className="label">条件(可选)</label><input className="input" value={f.cond} onChange={(e) => setF({ ...f, cond: e.target.value })} />
      <label className="label">来源</label><input className="input" value={f.src} onChange={(e) => setF({ ...f, src: e.target.value })} placeholder="第 12 章 · 第 3 段" />
      <div className="callout info mt sm">预览:<b>{nodeName(f.from)}</b> {f.directed ? '→' : '↔'} <b>{nodeName(f.to)}</b>({f.label || '未命名关系'}),自第 {f.start} 章起生效,将刷新人物档案与图谱。</div>
      {err && <div className="callout bad mt-sm"><AlertTriangle size={15} />{err}</div>}
    </Modal>
  )
}
