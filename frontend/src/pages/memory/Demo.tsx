import { useState } from 'react'
import { useApp } from '../../store'
import { SUMMARIES, FORESHADOWS, CONSISTENCY } from '../../data'
import { Badge, Empty, PageHead } from '../../ui'
import { Loader2 } from 'lucide-react'

export function Summaries() {
  const { facts, chapterStatus, open, setDraft, draft, go, showToast } = useApp()
  const [no, setNo] = useState(11)
  const [rebuilding, setRebuilding] = useState(false)
  const done12 = chapterStatus === '定稿'
  const list = [...SUMMARIES.map((s) => ({ ...s, ok: true })), { no: 12, title: '雨夜', text: '', events: [], rev: '', updated: '', ok: done12 }]
  const cur = list.find((s) => s.no === no)!
  const f12 = facts.filter((f: any) => f.chapter === 12 && f.status === 'confirmed')
  const chFacts = facts.filter((f: any) => f.chapter === no && f.status === 'confirmed')
  const rebuild = () => { setRebuilding(true); setTimeout(() => { setRebuilding(false); showToast('摘要已重建') }, 1200) }
  return (
    <>
      <PageHead title="前情摘要" desc="摘要来自已定稿章节与已确认事实。未定稿的章节不会生成确认摘要。" />
      <div className="split">
        <div className="card" style={{ padding: 10 }}><h5 style={{ padding: 6, fontFamily: 'var(--sans)' }}>卷章</h5><div className="side-list">{list.map((s) => <button key={s.no} className={no === s.no ? 'on' : ''} onClick={() => setNo(s.no)}><span>第 {s.no} 章 {s.title}</span>{s.ok ? <Badge tone="green">定稿</Badge> : <Badge tone="amber">未定稿</Badge>}</button>)}</div></div>
        <div className="card">
          {!cur.ok ? <Empty title="本章尚无确认摘要" desc="第 12 章尚未定稿。可以继续在写作台阅读原文,定稿并确认事实后会自动生成。" action={<button className="btn" onClick={() => go('C03')}>打开原文</button>} /> : (
            <>
              <div className="row sp"><h3>第 {cur.no} 章 · {cur.title}</h3><div className="row gap-sm"><span className="xs muted">{cur.no === 12 ? '来源版本:最新定稿' : `${cur.rev} · 更新 ${cur.updated}`}</span><button className="btn sm" onClick={rebuild} disabled={rebuilding}>{rebuilding ? <><Loader2 size={12} className="spin" />重建中(原文仍可打开)</> : '重建'}</button></div></div>
              <p style={{ lineHeight: 1.9, margin: '12px 0', fontFamily: 'var(--serif)' }}>{cur.no === 12 ? `雨夜,沈砚在北门外与魏烬交手。${f12.map((f: any) => f.text).join(';') || '本章事实已确认'}。` : cur.text}</p>
              <h5 style={{ fontFamily: 'var(--sans)', margin: '14px 0 6px' }}>关键事件</h5>
              <ul className="sm" style={{ lineHeight: 2, margin: 0, paddingLeft: 18 }}>{(cur.no === 12 ? f12.map((f: any) => f.text) : cur.events).map((e: string) => <li key={e}>{e}</li>)}</ul>
              {chFacts.length > 0 && <p className="sm muted mt">已确认事实 {chFacts.length} 条</p>}
              <div className="row gap-sm mt">
                <button className="btn sm" onClick={() => open('evidence', { title: `第 ${cur.no} 章摘要证据`, ref: `第 ${cur.no} 章`, quote: cur.text || '雨夜决斗', chapter: cur.no })}>定位证据</button>
                <button className="btn sm" onClick={() => { setDraft({ ...draft, refs: [...new Set([...draft.refs, `摘要:第 ${cur.no} 章前情`])] }); showToast('已引用到随文对话') }}>引用到 AI 对话</button>
              </div>
            </>)}
        </div>
      </div>
    </>
  )
}

export function Foreshadows() {
  const { open, go, showToast } = useApp()
  const [rows, setRows] = useState(FORESHADOWS)
  const [f, setF] = useState('全部')
  const tone = (s: string): any => (s === '已回收' ? 'green' : s === '逾期' ? 'red' : s === '推进中' ? 'blue' : s === '未设期限' ? 'gray' : 'amber')
  const list = rows.filter((r) => f === '全部' || r.status === f)
  const set = (id: string, status: string) => { setRows(rows.map((r) => (r.id === id ? { ...r, status } : r))); showToast(`已标记为“${status}”`) }
  return (
    <>
      <PageHead title="伏笔追踪" desc="逾期只提醒,不会自动判定已回收。回收需要你确认。" actions={<button className="btn" onClick={() => showToast('已登记新伏笔(示意)')}>登记伏笔</button>} />
      {rows.some((r) => r.status === '逾期') && <div className="callout warn" style={{ marginBottom: 12 }}>有 1 条伏笔已超过预期回收章,请确认是否需要补写。</div>}
      <div className="row gap-sm" style={{ marginBottom: 12 }}>{['全部', '未回收', '推进中', '逾期', '未设期限', '已回收'].map((s) => <button key={s} className={`chip ${f === s ? 'on' : ''}`} onClick={() => setF(s)}>{s}</button>)}</div>
      {list.length === 0 ? <div className="card muted">没有该状态的伏笔。</div> : (
        <table className="t"><thead><tr><th>伏笔</th><th>埋设章</th><th>预期回收</th><th>关联人物</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>{list.map((r) => (
            <tr key={r.id}><td><b>{r.title}</b><div className="xs muted">{r.note}</div></td><td>第 {r.plant} 章</td><td>{r.expect ? `第 ${r.expect} 章` : <span className="muted">未设</span>}</td><td>{r.who}</td><td><Badge tone={tone(r.status)}>{r.status}</Badge></td>
              <td><div className="row gap-sm wrap"><button className="btn sm" onClick={() => open('evidence', { title: r.title, ref: r.evidence, quote: r.note || r.title, chapter: r.plant })}>证据</button><button className="btn sm" onClick={() => go('C03')}>跳回原章</button>{r.status !== '已回收' && <><button className="btn sm" onClick={() => set(r.id, '推进中')}>推进</button><button className="btn sm primary" onClick={() => open('confirm', { title: '确认回收伏笔', danger: false, confirmText: '确认回收', body: <>将“{r.title}”标记为已回收。撤销定稿后状态会恢复。</>, onConfirm: () => set(r.id, '已回收') })}>回收</button><button className="btn sm ghost" onClick={() => set(r.id, '已放弃')}>放弃</button></>}</div></td></tr>))}</tbody></table>)}
    </>
  )
}

export function Consistency() {
  const { go, setDraft, draft, showToast } = useApp()
  const [items, setItems] = useState(CONSISTENCY.map((c) => ({ ...c, exception: false })))
  const [run, setRun] = useState<'idle' | 'run' | 'done'>('done')
  const [fail, setFail] = useState(false)
  const [lvl, setLvl] = useState('全部')
  const recheck = () => { setRun('run'); setTimeout(() => { setRun('done'); setFail((f) => !f) }, 1300) }
  const list = items.filter((i) => lvl === '全部' || i.level === lvl)
  return (
    <>
      <PageHead title="一致性检查" desc="确认冲突与待证实的推测分开展示,双侧证据可定位原文。" actions={<button className="btn primary" onClick={recheck} disabled={run === 'run'}>{run === 'run' ? '核对中…' : '重新核对'}</button>} />
      <div className="callout info" style={{ marginBottom: 12 }}>检查范围:第 9–12 章 · 视角:作者 · 维度:路程、技能、动机、时间、设定{fail && <b style={{ color: 'var(--accent)' }}> · 本次失败,未查部分:第 11–12 章的时间线核对</b>}</div>
      <div className="row gap-sm" style={{ marginBottom: 12 }}>{['全部', '确认冲突', '待证实'].map((s) => <button key={s} className={`chip ${lvl === s ? 'on' : ''}`} onClick={() => setLvl(s)}>{s}</button>)}</div>
      {list.length === 0 ? <div className="card muted">没有该类问题。本次检查范围:第 9–12 章。</div> : list.map((i) => (
        <div key={i.id} className="card" style={{ marginBottom: 12 }}>
          <div className="row sp"><div className="row gap-sm"><Badge tone={i.level === '确认冲突' ? 'red' : 'amber'}>{i.level}</Badge><Badge>{i.kind}</Badge><h4 style={{ margin: 0 }}>{i.title}</h4></div><span className="xs muted">{i.chapters}</span></div>
          <div className="grid g2 mt-sm"><div className="quote sm"><span className="xs muted">证据 A</span><br />{i.a}</div><div className="quote sm"><span className="xs muted">证据 B</span><br />{i.b}</div></div>
          {i.exception && <p className="sm mt-sm" style={{ color: 'var(--jade)' }}>已标明为例外,不再提示。</p>}
          <div className="row gap-sm mt-sm"><button className="btn sm" onClick={() => go('C03')}>定位原文</button><button className="btn sm" onClick={() => setItems(items.map((x) => (x.id === i.id ? { ...x, exception: true } : x)))}>标明例外</button><button className="btn sm primary" onClick={() => { setDraft({ ...draft, task: '改写', text: `修订:${i.title}。请在不改变事实的前提下调整相关描写。` }); go('C03'); showToast('已把修订任务放入随文对话') }}>发起 AI 修订</button></div>
        </div>))}
    </>
  )
}
