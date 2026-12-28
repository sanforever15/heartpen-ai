import { useEffect, useRef, useState } from 'react'
import { Search, Star, FileUp, AlertTriangle, WifiOff } from 'lucide-react'
import { useApp } from '../../store'
import { LIB_BOOKS } from '../../data'
import { Badge, Drawer, Modal, PageHead } from '../../ui'

export function SearchPage() {
  const { prefs, lib, setLib, go, showToast } = useApp()
  const [q, setQ] = useState('仙侠群像')
  const [genre, setGenre] = useState('全部')
  const [status, setStatus] = useState('全部')
  const [online, setOnline] = useState(false)
  const [detail, setDetail] = useState<string | null>(null)
  const offline = prefs.offline
  const useRemote = online && !offline
  const list = LIB_BOOKS.filter((b) => (useRemote || b.source === '本地书单') && (!q || b.title.includes(q) || b.genre.includes(q) || b.author.includes(q)) && (genre === '全部' || b.genre.includes(genre)) && (status === '全部' || b.status === status))
  return (
    <>
      <PageHead title="小说搜索" desc="先搜本地书单与收藏;需要时再联网查询已审核书目接口。只发送你主动输入的检索词。" actions={<button className="btn" onClick={() => go('L05')}>我的素材卡</button>} />
      {offline && <div className="callout warn" style={{ marginBottom: 12 }}><WifiOff size={15} />纯离线模式:只查询本地书单。可在“偏好与隐私”中关闭。</div>}
      <div className="card row gap wrap" style={{ marginBottom: 14 }}>
        <div className="row grow" style={{ position: 'relative', minWidth: 220 }}><Search size={14} style={{ position: 'absolute', left: 10, color: 'var(--muted)' }} /><input className="input" style={{ paddingLeft: 30 }} value={q} onChange={(e) => setQ(e.target.value)} placeholder="书名 / 作者 / 题材" aria-label="检索词" /></div>
        <select className="select" style={{ width: 120 }} value={genre} onChange={(e) => setGenre(e.target.value)} aria-label="题材">{['全部', '仙侠', '奇幻', '志怪'].map((g) => <option key={g}>{g}</option>)}</select>
        <select className="select" style={{ width: 110 }} value={status} onChange={(e) => setStatus(e.target.value)} aria-label="状态">{['全部', '连载', '完结'].map((g) => <option key={g}>{g}</option>)}</select>
        <label className="check"><input type="checkbox" checked={useRemote} disabled={offline} onChange={(e) => setOnline(e.target.checked)} />联网查询</label>
      </div>
      {useRemote && <div className="callout warn sm" style={{ marginBottom: 12 }}><AlertTriangle size={14} />部分来源失败:Google Books 请求超时(今天 12:03),其余来源结果已保留。</div>}
      {list.length === 0 ? <div className="card muted" style={{ textAlign: 'center', padding: 40 }}>没有匹配的书目。<div className="mt-sm"><button className="btn sm" onClick={() => { setQ(''); setGenre('全部'); setStatus('全部') }}>清除筛选</button></div></div> : (
        <table className="t"><thead><tr><th>书名</th><th>作者</th><th>题材</th><th>状态</th><th>来源</th><th>可用权限</th><th /></tr></thead>
          <tbody>{list.map((b) => (
            <tr key={b.id} className="click" onClick={() => setDetail(b.id)}>
              <td><b>{b.title}</b></td><td>{b.author}</td><td>{b.genre}</td><td>{b.status}</td><td><Badge tone={b.source === '本地书单' ? 'gray' : 'blue'}>{b.source}</Badge></td>
              <td>{lib.imported.includes(b.id) ? <Badge tone="green">已授权文本</Badge> : <Badge tone="amber">仅书目</Badge>}</td>
              <td><button className="icon-btn" aria-label="收藏" onClick={(e) => { e.stopPropagation(); setLib({ ...lib, fav: lib.fav.includes(b.id) ? lib.fav.filter((x: string) => x !== b.id) : [...lib.fav, b.id] }); showToast(lib.fav.includes(b.id) ? '已取消收藏' : '已收藏书目') }}><Star size={15} fill={lib.fav.includes(b.id) ? '#a97a21' : 'none'} color="#a97a21" /></button></td></tr>))}</tbody></table>)}
      {detail && <BookDrawer id={detail} onClose={() => setDetail(null)} />}
    </>
  )
}

function BookDrawer({ id, onClose }: { id: string; onClose: () => void }) {
  const { lib, go, setLib } = useApp()
  const [imp, setImp] = useState(false)
  const b = LIB_BOOKS.find((x) => x.id === id)!
  const has = lib.imported.includes(id)
  return (
    <Drawer title={b.title} sub={`${b.author} · ${b.year}`} onClose={onClose}
      footer={<><button className="btn" onClick={() => setImp(true)}><FileUp size={14} />关联自有文本</button><button className="btn primary" disabled={!has} onClick={() => { onClose(); go('L04') }}>拆书分析</button></>}>
      <p style={{ lineHeight: 1.8 }}>{b.intro}</p>
      <dl className="kv mt"><dt>题材</dt><dd>{b.genre}</dd><dt>来源</dt><dd>{b.source}<br /><a href="#" onClick={(e) => e.preventDefault()}>前往原站 ↗</a></dd><dt>可用权限</dt><dd>{has ? <>本地分析{lib.cloud[id] ? '、云端处理' : ''}(训练许可:关闭)</> : '仅书目,全文内容已隐藏'}</dd></dl>
      {!has && <div className="callout info mt sm">“拆书分析”不可用:缺少可分析的文本或授权。可通过“关联自有文本”导入你有权使用的稿件。</div>}
      {imp && <ImportAuth id={id} onClose={() => setImp(false)} />}
    </Drawer>
  )
}

/* L03 */
function ImportAuth({ id, onClose }: { id: string; onClose: () => void }) {
  const { lib, setLib, showToast } = useApp()
  const [cloud, setCloud] = useState(false)
  const [src, setSrc] = useState('我本人持有')
  return (
    <Modal title="资料导入与授权" onClose={onClose} footer={<><button className="btn" onClick={onClose}>取消</button><button className="btn primary" onClick={() => { setLib({ ...lib, imported: [...new Set([...lib.imported, id])], cloud: { ...lib.cloud, [id]: cloud } }); onClose(); showToast('已入库。可随时在此更新或撤销许可。') }}>确认入库</button></>}>
      <div className="callout info sm">文件:群仙谱_授权稿.txt · 共 3 章样例(分章预览:第一章 / 第二章 / 第三章)</div>
      <label className="label">权利来源</label><select className="select" value={src} onChange={(e) => setSrc(e.target.value)}><option>我本人持有</option><option>作者书面授权</option><option>公版 / 开放许可</option></select>
      <label className="label">授权期限</label><select className="select"><option>长期</option><option>至 2027-12-31(到期后停止引用)</option></select>
      <h5 style={{ margin: '16px 0 6px', fontFamily: 'var(--sans)' }}>允许用途(未知用途默认关闭)</h5>
      <div className="col gap-sm">
        <label className="check"><input type="checkbox" checked readOnly />本地分析</label>
        <label className="check"><input type="checkbox" checked={cloud} onChange={(e) => setCloud(e.target.checked)} />云端处理(发送片段给模型服务)</label>
        <label className="check" style={{ opacity: .55 }}><input type="checkbox" disabled />用于模型训练 <span className="muted sm">(首版不启动训练)</span></label>
      </div>
      <p className="sm muted mt">撤销授权会停止引用并提示清理缓存,影响清单会在撤销前列出。</p>
    </Modal>
  )
}

/* L04 */
export function AnalysisPage() {
  const { lib, cards, setCards, showToast, go } = useApp()
  const [chap, setChap] = useState(31)
  const [kinds, setKinds] = useState<string[]>(['节奏'])
  const [state, setState] = useState<'idle' | 'run' | 'done' | 'fail'>('idle')
  const [pct, setPct] = useState(0)
  const timer = useRef<any>(null)
  const ok = lib.imported.includes('lb1')
  useEffect(() => () => clearInterval(timer.current), [])
  const run = () => {
    setState('run'); setPct(0); clearInterval(timer.current)
    timer.current = setInterval(() => setPct((p) => { if (p >= 100) { clearInterval(timer.current); setState('done'); return 100 } return p + 20 }), 350)
  }
  const cancel = () => { clearInterval(timer.current); setState('idle') }
  if (!ok) return <div className="callout warn"><AlertTriangle size={15} />没有已授权的资料。请先在“小说搜索”中为书目关联自有文本。<button className="btn sm" onClick={() => go('L01')}>去搜索</button></div>
  return (
    <>
      <PageHead title="拆书分析 · 群仙谱" desc="只对已授权文本分析。结果带证据,核实后再保存为素材卡。" />
      <div className="grid" style={{ gridTemplateColumns: '200px 1fr 300px' }}>
        <div className="card" style={{ padding: 10 }}><h5 style={{ padding: 6, fontFamily: 'var(--sans)' }}>原文章节</h5><div className="side-list">{[29, 30, 31, 32].map((n) => <button key={n} className={chap === n ? 'on' : ''} onClick={() => setChap(n)}>第 {n} 章</button>)}</div></div>
        <div className="card">
          <div className="row gap wrap">{['节奏', '冲突', '视角', '伏笔'].map((k) => <button key={k} className={`chip ${kinds.includes(k) ? 'on' : ''}`} onClick={() => setKinds(kinds.includes(k) ? kinds.filter((x) => x !== k) : [...kinds, k])}>{k}</button>)}<span className="grow" />
            {state === 'run' ? <button className="btn" onClick={cancel}>取消</button> : <button className="btn primary" disabled={kinds.length === 0} onClick={run}>执行分析</button>}</div>
          {state === 'run' && <div className="mt"><div className="progress"><i style={{ width: pct + '%' }} /></div><p className="sm muted mt-sm">分析第 {chap} 章…{pct}%</p></div>}
          {state === 'done' && (
            <div className="mt">
              <h4>第 {chap} 章 · {kinds.join(' / ')}</h4>
              <p style={{ lineHeight: 1.9, marginTop: 8 }}>本章以三次短促的冲突切换推进:开场用对白铺垫(慢),中段两条线交替切镜(快),结尾用一句留白收束(缓)。切换间隔约 600–800 字,每次切换都带有一个信息增量。</p>
              <div className="callout info sm mt-sm">证据:第 {chap} 章 · 第 4、11、19 段。分析结果需核实后才可保存。</div>
            </div>)}
          {state === 'idle' && <p className="muted sm mt">选择章节与分析维度后执行。失败可按章重试,权限失效时将阻止继续。</p>}
        </div>
        <div className="card"><h4>卡片草稿</h4>
          {state === 'done' ? <><p className="sm mt-sm"><b>群像战斗的节奏切换</b></p><p className="sm muted">节奏 · 来源:群仙谱 第 {chap} 章</p><button className="btn primary sm mt" onClick={() => { setCards([{ id: 'c' + Date.now(), title: `第 ${chap} 章节奏切换(新)`, type: kinds[0], book: '群仙谱', evidence: `第 ${chap} 章 · 第 4/11/19 段`, tags: kinds, use: '仅供本书构思参考', valid: true }, ...cards]); showToast('已核实并保存到素材卡'); go('L05') }}>核实并保存为素材卡</button></> : <p className="muted sm mt-sm">分析完成后在此生成草稿。</p>}
        </div>
      </div>
    </>
  )
}

/* L05 */
export function CardsPage() {
  const { cards, draft, setDraft, go, showToast } = useApp()
  const [q, setQ] = useState('')
  const [picked, setPicked] = useState<string[]>([])
  const list = cards.filter((c: any) => !q || c.title.includes(q) || c.tags.some((t: string) => t.includes(q)) || c.type.includes(q))
  const add = () => {
    const refs = picked.map((id) => '素材卡:' + cards.find((c: any) => c.id === id).title)
    setDraft({ ...draft, refs: [...new Set([...draft.refs, ...refs])] }); showToast(`已将 ${refs.length} 张素材卡加入本次对话`)
  }
  return (
    <>
      <PageHead title="素材卡检索" desc="素材卡来自已授权资料。授权失效的卡片不会被发送,参考人物不进入本书事实。"
        actions={<><button className="btn" disabled={!picked.length} onClick={add}>加入本次对话({picked.length})</button><button className="btn primary" disabled={!picked.length} onClick={() => { add(); setDraft({ ...draft, task: '构思', text: '参考所选素材卡的方法,为第 12 章雨战生成原创构思(不得复用原书情节)。' }); go('A01') }}>生成原创构思</button></>} />
      <div className="row" style={{ position: 'relative', marginBottom: 12, maxWidth: 320 }}><Search size={14} style={{ position: 'absolute', left: 10, color: 'var(--muted)' }} /><input className="input" style={{ paddingLeft: 30 }} placeholder="关键词 / 标签 / 类型" value={q} onChange={(e) => setQ(e.target.value)} aria-label="搜索素材卡" /></div>
      {list.length === 0 ? <div className="card muted">无结果。<button className="btn sm" onClick={() => setQ('')}>重置筛选</button></div> : (
        <div className="grid ga">{list.map((c: any) => (
          <div key={c.id} className="card" style={{ opacity: c.valid ? 1 : .7 }}>
            <label className="check"><input type="checkbox" disabled={!c.valid} checked={picked.includes(c.id)} onChange={() => setPicked(picked.includes(c.id) ? picked.filter((x) => x !== c.id) : [...picked, c.id])} /><div><b>{c.title}</b><div className="row gap-sm mt-sm wrap"><Badge tone="blue">{c.type}</Badge>{c.tags.map((t: string) => <Badge key={t}>{t}</Badge>)}</div></div></label>
            <p className="sm muted mt-sm">来源:{c.book} · {c.evidence}</p>
            <p className="sm mt-sm">{c.valid ? c.use : <span style={{ color: 'var(--accent)' }}>{c.use}</span>}</p>
          </div>))}</div>)}
    </>
  )
}
