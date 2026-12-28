import { useState } from 'react'
import { Plus, Search, Upload, AlertTriangle } from 'lucide-react'
import { useApp } from '../../store'
import { SETTINGS_CARDS, HISTORY, PLACES, POWER_TREE } from '../../data'
import { Badge, Drawer, PageHead, Tabs } from '../../ui'

const statusTone = (s: string): any => (s === '已确认' ? 'green' : s === '草案' ? 'amber' : 'gray')

export function WorldOverview() {
  const { viewChapter, go, showToast } = useApp()
  const [cat, setCat] = useState('全部')
  const [q, setQ] = useState('')
  const [sel, setSel] = useState('s2')
  const [drawer, setDrawer] = useState<string | null>(null)
  const cats = ['全部', '地点', '宗门与组织', '规则']
  const view = (c: any) => (c.id === 's4'
    ? viewChapter >= 13
      ? { ...c, status: '已确认', summary: '第 13 章起,雾港夜间禁止一切明火(含码头)。' }
      : { ...c, status: '已确认', summary: '旧规则:仅码头区域夜间禁火。(第 13 章起改为全城禁火)' }
    : c)
  const list = SETTINGS_CARDS.map(view).filter((c) => (cat === '全部' || c.cat === cat) && (!q || c.name.includes(q) || c.summary.includes(q)))
  const cur = view(SETTINGS_CARDS.find((c) => c.id === sel)!)
  return (
    <>
      <PageHead title="世界设定总览" desc={`当前显示第 ${viewChapter} 章生效的版本。草案、已确认和废止分开标注。`}
        actions={<><button className="btn" onClick={() => go('W03')}>世界历史</button><button className="btn" onClick={() => go('W04')}>世界地图</button><button className="btn" onClick={() => go('W05')}>力量体系</button><button className="btn primary" onClick={() => setDrawer('new')}><Plus size={14} />新建设定</button></>} />
      <div className="split r" style={{ gridTemplateColumns: '180px 1fr 320px' }}>
        <div className="card" style={{ padding: 10 }}>
          <div className="row" style={{ position: 'relative', marginBottom: 8 }}><Search size={13} style={{ position: 'absolute', left: 9, color: 'var(--muted)' }} /><input className="input" style={{ paddingLeft: 28 }} placeholder="搜索设定" value={q} onChange={(e) => setQ(e.target.value)} aria-label="搜索设定" /></div>
          <div className="side-list">{cats.map((c) => <button key={c} className={cat === c ? 'on' : ''} onClick={() => setCat(c)}>{c}</button>)}</div>
        </div>
        <div className="grid" style={{ alignContent: 'start' }}>
          {list.length === 0 && <div className="card muted">没有匹配的设定。<button className="btn sm" onClick={() => { setQ(''); setCat('全部') }}>清除筛选</button></div>}
          {list.map((c) => (
            <button key={c.id} className="card hover" style={{ textAlign: 'left', cursor: 'pointer', borderColor: sel === c.id ? 'var(--accent)' : undefined }} onClick={() => { setSel(c.id); if (c.drawer) setDrawer(c.id) }}>
              <div className="row sp"><h4 style={{ margin: 0 }}>{c.name}</h4><div className="row gap-sm"><Badge>{c.cat}</Badge><Badge tone={statusTone(c.status)}>{c.status}</Badge></div></div>
              <p className="sm" style={{ color: 'var(--ink2)', marginTop: 6 }}>{c.summary}</p>
            </button>))}
        </div>
        <div className="card" style={{ position: 'sticky', top: 0 }}>
          <h4>{cur.name}</h4><p className="muted sm" style={{ marginBottom: 10 }}>{cur.cat} · <Badge tone={statusTone(cur.status)}>{cur.status}</Badge></p>
          <p style={{ lineHeight: 1.8 }}>{cur.summary}</p>
          <div className="callout info mt sm">按章节查看:切换顶部“章节”可看到不同时间点的有效版本。旧章保留历史规则。</div>
          <div className="row gap-sm mt"><button className="btn sm" onClick={() => go('G01')}>在图谱中查看</button><button className="btn sm" onClick={() => showToast('已跳转至关联章节(示意)')}>关联章节</button></div>
        </div>
      </div>
      {drawer && <OrgDrawer id={drawer} onClose={() => setDrawer(null)} />}
    </>
  )
}

/* W02 */
function OrgDrawer({ id, onClose }: { id: string; onClose: () => void }) {
  const { showToast, go } = useApp()
  const base = SETTINGS_CARDS.find((c) => c.id === id)
  const [name, setName] = useState(base?.name ?? '')
  const [parent, setParent] = useState('(无)')
  const [seat, setSeat] = useState(id === 's3' ? '潮汐台' : '雾港 · 港务司衙署')
  const [from, setFrom] = useState('第 1 章')
  const cyc = parent === name && name !== ''
  const dup = name === '港务司' && id === 'new'
  return (
    <Drawer title={id === 'new' ? '新建设定' : `国家与宗门设定 · ${name}`} sub="确认前可查看受影响的章节" onClose={onClose} width={420}
      footer={<><button className="btn" onClick={onClose}>取消</button><button className="btn primary" disabled={cyc || !name} onClick={() => { onClose(); showToast('设定已保存,旧章保留历史版本') }}>确认修改</button></>}>
      <label className="label" style={{ marginTop: 0 }}>名称</label>
      <input className="input" value={name} onChange={(e) => setName(e.target.value)} />
      {dup && <div className="err-t">已有同名设定“港务司”,请区分。</div>}
      <label className="label">类型</label><select className="select"><option>宗门/组织</option><option>国家</option><option>地点</option></select>
      <label className="label">驻地</label><input className="input" value={seat} onChange={(e) => setSeat(e.target.value)} />
      <label className="label">隶属于</label>
      <select className="select" value={parent} onChange={(e) => setParent(e.target.value)}><option>(无)</option><option>{name}</option><option>雾港城防</option></select>
      {cyc && <div className="err-t">不能隶属于自身(禁止循环隶属)。</div>}
      <label className="label">组织层级与职位</label>
      <div className="tag-cloud"><span className="chip">司长</span><span className="chip">书记官</span><span className="chip">守夜人</span><button className="chip"><Plus size={11} />职位</button></div>
      <label className="label">法令与盟约</label>
      <div className="tag-cloud"><span className="chip">禁火令(第 13 章起)</span><span className="chip">夜巡制(废止)</span></div>
      <label className="label">生效起始</label>
      <select className="select" value={from} onChange={(e) => setFrom(e.target.value)}>{['第 1 章', '第 8 章', '第 13 章'].map((x) => <option key={x}>{x}</option>)}</select>
      <div className="callout warn mt"><AlertTriangle size={15} /><div>确认后将影响:第 8–12 章 共 3 处引用(规则“夜巡制”、人物“顾青螺”职位)。</div></div>
      <div className="row gap-sm mt"><button className="btn sm" onClick={() => { onClose(); go('H02') }}>成员 → 人物档案</button><button className="btn sm" onClick={() => { onClose(); go('G01') }}>关系 → 图谱</button></div>
    </Drawer>
  )
}

/* W03 */
export function WorldHistory() {
  const { open, go } = useApp()
  const [order, setOrder] = useState('story')
  const list = [...HISTORY].sort((a, b) => (order === 'story' ? a.order - b.order : a.chapter - b.chapter))
  return (
    <>
      <PageHead title="世界历史" desc="分开记录实际发生顺序与读者得知顺序,支持倒叙。年代未知时只排先后。" actions={<Tabs items={[['story', '故事时间'], ['chapter', '披露章节']]} value={order} onChange={setOrder} />} />
      <div className="rail">
        {list.map((h) => (
          <div key={h.id}>
            <div className="card" style={{ maxWidth: 720 }}>
              <div className="row sp"><div><span className="muted sm">{h.story}</span><h4 style={{ margin: '2px 0 0' }}>{h.title}</h4></div><Badge tone="blue">第 {h.chapter} 章披露</Badge></div>
              <p className="sm muted mt-sm">地点:{h.place} · 参与者:{h.who}</p>
              {order === 'chapter' && <p className="sm" style={{ color: 'var(--amber)' }}>倒叙:读者得知顺序与实际发生顺序不同(发生序 #{h.order})</p>}
              <div className="row gap-sm mt-sm"><button className="btn sm" onClick={() => open('evidence', { title: h.title, ref: `第 ${h.chapter} 章`, quote: h.title + '。', chapter: h.chapter })}>原文证据</button><button className="btn sm" onClick={() => go('H03')}>联动人物经历</button></div>
            </div>
          </div>))}
      </div>
    </>
  )
}

/* W04 */
export function WorldMap() {
  const { showToast, go } = useApp()
  const [sel, setSel] = useState('p3')
  const [view, setView] = useState('map')
  const [note, setNote] = useState(false)
  const cur = PLACES.find((p) => p.id === sel)!
  return (
    <>
      <PageHead title="世界地图" desc="使用相对坐标;没有比例尺时不会从像素距离推断行程。路线耗时由作者手动维护。"
        actions={<><Tabs items={[['map', '地图'], ['list', '文字列表']]} value={view} onChange={setView} /><button className="btn" onClick={() => showToast('选择授权底图后将先预览并重新校准(示意)')}><Upload size={14} />导入授权底图</button></>} />
      <div className="split r">
        {view === 'map' ? (
          <div className="map" aria-label="雾港示意图">
            <svg viewBox="0 0 100 100" preserveAspectRatio="none" style={{ position: 'absolute', inset: 0, width: '100%', height: '100%' }}>
              <path d="M34 28 L48 46 L76 64" stroke="#a63a2b" strokeWidth=".6" strokeDasharray="1.6 1.2" fill="none" />
              <path d="M24 70 L48 46" stroke="#3d6b5c" strokeWidth=".5" fill="none" />
            </svg>
            {PLACES.map((p) => <button key={p.id} className={`pin ${sel === p.id ? 'on' : ''}`} style={{ left: p.x + '%', top: p.y + '%' }} onClick={() => setSel(p.id)}>{p.name}</button>)}
            <div className="legend"><span>虚线:北门 → 潮汐台(步行)</span><span>示意底图(未导入授权底图)</span></div>
          </div>
        ) : (
          <table className="t"><thead><tr><th>地点</th><th>类型</th><th>上级</th></tr></thead><tbody>{PLACES.map((p) => <tr key={p.id} className="click" onClick={() => setSel(p.id)}><td><b>{p.name}</b></td><td>{p.type}</td><td>{p.parent}</td></tr>)}</tbody></table>)}
        <div className="col gap">
          <div className="card"><h4>{cur.name}</h4><p className="muted sm">{cur.type} · 上级:{cur.parent}</p>
            <dl className="kv mt-sm"><dt>附近势力</dt><dd>{cur.id === 'p3' ? '烬门(据点)' : '港务司'}</dd><dt>关联事件</dt><dd>{cur.id === 'p3' ? '烬门旧地被收归(12 年前)' : '—'}</dd><dt>关联章节</dt><dd>第 3、8、12 章</dd></dl></div>
          <div className="card"><h4>路线与耗时</h4>
            <p className="sm mt-sm">北门 → 潮汐台 · 步行单程 <b>两刻钟</b>(手动维护)</p>
            <div className="callout bad mt-sm sm"><AlertTriangle size={14} /><div>第 12 章写“一刻钟内往返”,与已知路程冲突。<div className="row gap-sm mt-sm"><button className="btn sm" onClick={() => go('M04')}>查看冲突</button><button className="btn sm" onClick={() => { setNote(true); showToast('已补充例外:沈砚走了拆迁后的近路') }}>补充例外</button></div></div></div>
            {note && <p className="sm mt-sm" style={{ color: 'var(--jade)' }}>已标注例外:近路缩短一半路程。</p>}
            <p className="sm muted mt-sm">栈桥 → 港务司:耗时未知。未知距离不会被推算为时间。</p>
          </div>
        </div>
      </div>
    </>
  )
}

/* W05 */
export function PowerSystem() {
  const { go, viewChapter } = useApp()
  const [changing, setChanging] = useState(false)
  return (
    <>
      <PageHead title="力量体系" desc="世界观定义能力规则,人物中心记录习得时间,图谱展示克制方向。" actions={<><button className="btn" onClick={() => setChanging(!changing)}>修改规则</button><button className="btn" onClick={() => go('G01')}>查看克制网络</button></>} />
      {changing && <div className="callout warn" style={{ marginBottom: 14 }}><AlertTriangle size={15} /><div>将“听火诀·雨中失效”改为“雨中减弱”会影响:第 9、12 章共 2 处描写,沈砚、魏烬 2 位人物。需要先确认生效章节。</div></div>}
      <div className="grid g3">
        {POWER_TREE.map((p) => (
          <div key={p.realm} className="card">
            <h4>{p.realm}</h4>
            <div className="row gap-sm" style={{ margin: '8px 0 12px' }}>{p.stages.map((s, i) => <span key={s} className="chip" style={{ opacity: 1 - i * 0.15 }}>{s}</span>)}</div>
            <dl className="kv" style={{ gridTemplateColumns: '64px 1fr' }}><dt>代价</dt><dd>{p.cost}</dd><dt>适用环境</dt><dd>{p.env}</dd><dt>克制关系</dt><dd>{p.counter}</dd></dl>
            {p.counter.includes('待补充') && <div className="callout warn sm mt-sm">条件缺失:请补充听火诀被克制的前提。</div>}
            <p className="xs muted mt-sm">规则生效范围:第 1 章起 · 当前查看第 {viewChapter} 章</p>
          </div>))}
      </div>
      <div className="card mt"><h4>习得记录</h4><table className="t" style={{ marginTop: 8 }}><thead><tr><th>人物</th><th>技能</th><th>习得章</th><th>掌握程度</th></tr></thead><tbody><tr><td>沈砚</td><td>听火诀</td><td>第 9 章</td><td>入门</td></tr><tr><td>魏烬</td><td>烈焰刀势</td><td>第 5 章</td><td>大成</td></tr></tbody></table></div>
    </>
  )
}
