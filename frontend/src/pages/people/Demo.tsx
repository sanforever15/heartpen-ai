import { useState } from 'react'
import { Search, Plus, AlertTriangle, Quote } from 'lucide-react'
import { useApp } from '../../store'
import { CHARACTERS, ABILITIES, GROWTH } from '../../data'
import { Badge, Modal, PageHead } from '../../ui'

export function Roster() {
  const { setPerson, go, viewChapter, showToast } = useApp()
  const [q, setQ] = useState('')
  const [fac, setFac] = useState('全部')
  const [merge, setMerge] = useState(false)
  const facs = ['全部', '港务司', '烬门']
  const list = CHARACTERS.filter((c) => c.first <= viewChapter && (!q || c.name.includes(q) || c.alias.some((a) => a.includes(q))) && (fac === '全部' || c.faction.includes(fac)))
  return (
    <>
      <PageHead title="人物名册" desc={`当前显示第 ${viewChapter} 章前已登场的人物。重名不会自动合并。`} actions={<button className="btn primary" onClick={() => showToast('已新建空白人物档案(示意)')}><Plus size={14} />新建人物</button>} />
      <div className="callout warn" style={{ marginBottom: 14 }}><AlertTriangle size={15} /><div>检测到同名人物:“陆遥”(本作品)与“陆遥”(外传设定集)。<button className="btn sm" style={{ marginLeft: 8 }} onClick={() => setMerge(true)}>消歧与合并</button></div></div>
      <div className="row gap" style={{ marginBottom: 14 }}>
        <div className="row" style={{ position: 'relative' }}><Search size={14} style={{ position: 'absolute', left: 10, color: 'var(--muted)' }} /><input className="input" style={{ paddingLeft: 30, width: 240 }} placeholder="搜索姓名或别名" value={q} onChange={(e) => setQ(e.target.value)} aria-label="搜索人物" /></div>
        {facs.map((f) => <button key={f} className={`chip ${fac === f ? 'on' : ''}`} onClick={() => setFac(f)}>{f}</button>)}
      </div>
      {list.length === 0 ? <div className="card muted">没有匹配的人物。<button className="btn sm" onClick={() => { setQ(''); setFac('全部') }}>清除筛选</button></div> : (
        <div className="grid ga">
          {list.map((c) => (
            <button key={c.id} className="card hover" style={{ textAlign: 'left', cursor: 'pointer' }} onClick={() => { setPerson(c.id); go('H02') }}>
              <div className="row gap"><span className="seal" style={{ width: 40, height: 40, fontSize: 18, background: c.faction.includes('烬') ? '#3a3a3a' : 'var(--jade)', boxShadow: 'none', transform: 'none', borderRadius: 99 }}>{c.name[0]}</span>
                <div><h4 style={{ margin: 0 }}>{c.name}</h4><p className="muted sm">{c.alias.join(' / ')}</p></div></div>
              <p className="sm mt-sm" style={{ color: 'var(--ink2)' }}>{c.identity}</p>
              <div className="row gap-sm mt-sm"><Badge>{c.role}</Badge><Badge tone="blue">{c.faction}</Badge><Badge tone={c.confirmed ? 'green' : 'amber'}>{c.confirmed ? '作者确认' : '含 AI 推测'}</Badge></div>
            </button>))}
        </div>)}
      {merge && <MergeModal onClose={() => setMerge(false)} />}
    </>
  )
}

/* H04 */
function MergeModal({ onClose }: { onClose: () => void }) {
  const { showToast } = useApp()
  const fields: [string, string, string][] = [['身份', '沈砚同门,医者出身', '外传中的商人'], ['年龄', '(未填)', '29 岁'], ['首次登场', '第 1 章', '外传·序章']]
  const [pick, setPick] = useState<Record<string, number>>({})
  const ready = fields.every(([f]) => pick[f] !== undefined)
  return (
    <Modal title="人物消歧与合并" width={640} onClose={onClose} footer={<>
      <button className="btn" onClick={() => { onClose(); showToast('已保留为不同角色,以后不再提示') }}>保留为不同角色</button>
      <button className="btn primary" disabled={!ready} onClick={() => { onClose(); showToast('已合并(可在 24 小时内撤销)') }}>{ready ? '确认合并' : '请先选择互斥字段'}</button></>}>
      <p className="sm muted" style={{ marginBottom: 10 }}>两份档案关联:事件 6 / 3,关系 5 / 0。请逐字段选择保留的内容。</p>
      <table className="t"><thead><tr><th>字段</th><th>档案 A:陆遥(本作品)</th><th>档案 B:陆遥(外传)</th></tr></thead>
        <tbody>{fields.map(([f, a, b]) => (
          <tr key={f}><td>{f}</td>{[a, b].map((v, i) => <td key={i}><label className="check"><input type="radio" name={f} checked={pick[f] === i} onChange={() => setPick({ ...pick, [f]: i })} />{v}</label></td>)}</tr>))}</tbody></table>
    </Modal>
  )
}

/* H02 */
export function Profile() {
  const { person, setPerson, viewChapter, observer, go, open, setDraft, draft, showToast } = useApp()
  const c = CHARACTERS.find((x) => x.id === person)!
  const abilities = ABILITIES[c.id].filter((a) => a.learned <= viewChapter)
  const future = ABILITIES[c.id].some((a) => a.learned > viewChapter)
  const hideLu = c.id === 'lu' && observer !== '作者' && viewChapter >= 13
  return (
    <>
      <PageHead title={`人物档案 · ${c.name}`} desc={`按第 ${viewChapter} 章生效内容展示,不会显示未来才习得的能力。`}
        actions={<><select className="select" value={person} onChange={(e) => setPerson(e.target.value)} aria-label="切换人物">{CHARACTERS.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select>
          <button className="btn" onClick={() => go('H03')}>成长轨迹</button>
          <button className="btn primary" onClick={() => { if (!draft.refs.includes('人物:' + c.name)) setDraft({ ...draft, refs: [...draft.refs, '人物:' + c.name] }); showToast(`已将“人物:${c.name}”加入随文对话引用`) }}>引用至 AI 对话</button></>} />
      <div className="grid" style={{ gridTemplateColumns: '1fr 320px' }}>
        <div className="card">
          <dl className="kv" style={{ gridTemplateColumns: '90px 1fr' }}>
            <dt>身份</dt><dd>{c.identity}</dd><dt>别名</dt><dd>{c.alias.join('、')}</dd><dt>外貌</dt><dd>{c.look}</dd>
            <dt>性格</dt><dd>{c.trait} <Badge tone="green">作者确认</Badge></dd>
            <dt>目标</dt><dd>{c.goal} <Badge tone={c.confirmed ? 'green' : 'amber'}>{c.confirmed ? '作者确认' : 'AI 推测'}</Badge></dd>
            <dt>行为底线</dt><dd>{c.bottom} {!c.confirmed && <Badge tone="amber">待作者确认</Badge>}</dd>
            <dt>语气</dt><dd>{c.voice}</dd>
            <dt>首次登场</dt><dd>第 {c.first} 章</dd>
          </dl>
          <div className="quote mt row gap"><Quote size={16} color="var(--accent)" /><span>{c.quote}</span></div>
          {hideLu && <div className="callout info mt sm">当前视角下,该人物的部分档案仍受限。</div>}
        </div>
        <div className="col gap">
          <div className="card"><h4>技能与习得章</h4>
            <table className="t" style={{ marginTop: 8 }}><tbody>{abilities.map((a) => <tr key={a.name}><td><b>{a.name}</b></td><td>第 {a.learned} 章习得</td><td>{a.mastery}</td></tr>)}</tbody></table>
            {future && <p className="xs muted mt-sm">更多能力将在后续章节出现。</p>}
          </div>
          <div className="card"><h4>证据与关系</h4>
            <div className="col gap-sm mt-sm">
              <button className="btn sm" onClick={() => open('evidence', { title: `${c.name} · 首次登场`, ref: `第 ${c.first} 章`, quote: c.quote.replace(/[“”]/g, ''), chapter: c.first })}>查看原文证据</button>
              <button className="btn sm" onClick={() => go('G01')}>在知识图谱中查看关系</button>
            </div>
          </div>
        </div>
      </div>
    </>
  )
}

/* H03 */
export function Growth() {
  const { person, setPerson, go, showToast } = useApp()
  const [a, setA] = useState(9)
  const [b, setB] = useState(12)
  const g = GROWTH[person]
  const c = CHARACTERS.find((x) => x.id === person)!
  const labels: [string, 'realm' | 'motive' | 'injury' | 'belief'][] = [['境界', 'realm'], ['动机', 'motive'], ['伤病', 'injury'], ['认知/信念', 'belief']]
  const pick = (n: number) => { if (!g) return null; const ks = Object.keys(g).map(Number).sort((x, y) => x - y); const k = [...ks].reverse().find((k) => k <= n) ?? ks[0]; return g[k] }
  const A = pick(a), B = pick(b)
  const reason: Record<string, string> = { realm: '第 12 章前的修行与雨夜磨炼', motive: '第 11 章誓言后,目标转为“守约”', injury: '第 10 章夜航中受寒', belief: '誓言改变了对规则的看法' }
  return (
    <>
      <PageHead title={`经历与成长对比 · ${c.name}`} desc="比较任意两个章节的人物状态,定位触发变化的段落。" actions={<select className="select" value={person} onChange={(e) => setPerson(e.target.value)} aria-label="人物">{CHARACTERS.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select>} />
      {!g ? <div className="card muted">该人物暂无阶段记录。<button className="btn sm" onClick={() => showToast('已从章节提出候选阶段(示意)')}>从章节提出候选</button></div> : (
        <>
          <div className="row gap" style={{ marginBottom: 12 }}>
            <label className="sm">阶段 A <select className="select" style={{ width: 'auto' }} value={a} onChange={(e) => setA(Number(e.target.value))}>{[5, 9, 12].map((n) => <option key={n} value={n}>第 {n} 章</option>)}</select></label>
            <span className="muted">对比</span>
            <label className="sm">阶段 B <select className="select" style={{ width: 'auto' }} value={b} onChange={(e) => setB(Number(e.target.value))}>{[5, 9, 12].map((n) => <option key={n} value={n}>第 {n} 章</option>)}</select></label>
          </div>
          <table className="t"><thead><tr><th>维度</th><th>阶段 A(第 {a} 章)</th><th>阶段 B(第 {b} 章)</th><th>变化</th><th>触发原因</th></tr></thead>
            <tbody>{labels.map(([l, k]) => { const diff = A![k] !== B![k]; return (
              <tr key={k}><td><b>{l}</b></td><td>{A![k]}</td><td>{B![k]}</td><td>{diff ? <Badge tone="red">有变化</Badge> : <Badge>无变化</Badge>}</td><td>{diff ? <>{reason[k]} <button className="btn sm ghost" onClick={() => go('C03')}>定位段落</button></> : <span className="muted">—</span>}</td></tr>) })}</tbody></table>
          <div className="row gap mt"><button className="btn" onClick={() => go('M04')}>修订习得时间后核对一致性</button></div>
        </>)}
    </>
  )
}
