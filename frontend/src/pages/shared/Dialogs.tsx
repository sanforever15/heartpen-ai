import { useState } from 'react'
import { AlertTriangle, ShieldAlert, HardDriveDownload } from 'lucide-react'
import { useApp } from '../../store'
import { CHAPTER_12 } from '../../data'
import { Badge, Confirm, Drawer, Modal, Toggle } from '../../ui'

export function ConfirmHost() {
  const { ui, close } = useApp()
  const c = ui.confirm
  if (!c) return null
  return <Confirm title={c.title} body={c.body} confirmText={c.confirmText} danger={c.danger} onConfirm={c.onConfirm} onClose={() => close('confirm')} />
}

/* X03 */
export function SettingsModal() {
  const { prefs, setPrefs, close, open, providers, showToast } = useApp()
  const cloud = providers.filter((p: any) => p.kind === '云端').map((p: any) => p.name)
  return (
    <Modal title="偏好与隐私" width={560} onClose={() => close('settings')}
      footer={<><button className="btn" onClick={() => { setPrefs({ ...prefs, fontSize: 17, lineHeight: 2, offline: false, confirmSend: true }); showToast('已恢复默认设置') }}>恢复默认</button><button className="btn primary" onClick={() => close('settings')}>完成</button></>}>
      <h5 style={{ fontFamily: 'var(--sans)', color: 'var(--muted)' }}>写作显示</h5>
      <div className="row sp mt-sm"><label htmlFor="fs">正文字号 {prefs.fontSize}px</label><input id="fs" type="range" min={14} max={24} value={prefs.fontSize} onChange={(e) => setPrefs({ ...prefs, fontSize: Number(e.target.value) })} /></div>
      <div className="row sp mt-sm"><label htmlFor="lh">行距 {prefs.lineHeight}</label><input id="lh" type="range" min={1.5} max={2.6} step={0.1} value={prefs.lineHeight} onChange={(e) => setPrefs({ ...prefs, lineHeight: Number(Number(e.target.value).toFixed(1)) })} /></div>
      <div className="quote mt-sm" style={{ fontSize: prefs.fontSize, lineHeight: prefs.lineHeight }}>{CHAPTER_12[0].slice(0, 40)}……</div>
      <p className="sm muted mt-sm">快捷键:Ctrl+S 保存正文 · Ctrl+Enter 发送 · Esc 关闭最上层面板。输入法组词期间 Enter 只确认汉字。</p>
      <h5 style={{ fontFamily: 'var(--sans)', color: 'var(--muted)', marginTop: 20 }}>隐私与外发</h5>
      <div className="row sp mt-sm"><div>纯离线模式<div className="sm muted">禁用联网书源与远程推理</div></div><Toggle label="纯离线模式" on={prefs.offline} onChange={(v) => setPrefs({ ...prefs, offline: v })} /></div>
      {prefs.offline && <div className="callout warn sm mt-sm"><ShieldAlert size={14} /><div>受影响通道:{cloud.join('、')}(云端),以及“小说搜索”的联网查询。</div></div>}
      <div className="row sp mt-sm"><div>发送前确认外发<div className="sm muted">每次显示模型目的地、引用和费用</div></div><Toggle label="发送前确认" on={prefs.confirmSend} onChange={(v) => setPrefs({ ...prefs, confirmSend: v })} /></div>
      <h5 style={{ fontFamily: 'var(--sans)', color: 'var(--muted)', marginTop: 20 }}>备份</h5>
      <div className="row gap mt-sm"><input className="input" value={prefs.backupPath} onChange={(e) => setPrefs({ ...prefs, backupPath: e.target.value })} aria-label="备份位置" /><button className="btn" onClick={() => { close('settings'); open('backup') }}>备份与恢复</button></div>
    </Modal>
  )
}

/* X04 */
export function BackupModal() {
  const { close, showToast, open } = useApp()
  const [snaps, setSnaps] = useState([
    { id: 1, time: '今天 02:00', size: '18.4 MB', fmt: '完整归档', ok: true },
    { id: 2, time: '12-25 02:00', size: '18.1 MB', fmt: '完整归档', ok: true },
    { id: 3, time: '12-20 02:00', size: '—', fmt: '完整归档', ok: false },
    { id: 4, time: '2027-03 导出', size: '19.0 MB', fmt: '归档 v2(版本过高)', ok: false },
  ])
  return (
    <Modal title="备份与恢复" width={620} onClose={() => close('backup')} footer={<><button className="btn" onClick={() => close('backup')}>关闭</button><button className="btn primary" onClick={() => { setSnaps([{ id: Date.now(), time: '刚刚', size: '18.5 MB', fmt: '完整归档', ok: true }, ...snaps]); showToast('备份完成,校验通过') }}><HardDriveDownload size={14} />立即备份</button></>}>
      <table className="t"><thead><tr><th>备份时间</th><th>大小</th><th>格式</th><th>校验</th><th /></tr></thead>
        <tbody>{snaps.map((s) => (
          <tr key={s.id}><td>{s.time}</td><td>{s.size}</td><td>{s.fmt}</td><td>{s.ok ? <Badge tone="green">通过</Badge> : <Badge tone="red">{s.fmt.includes('过高') ? '版本过高' : '已损坏'}</Badge>}</td>
            <td><button className="btn sm" disabled={!s.ok} onClick={() => { close('backup'); showToast('已恢复为新作品《雾港(恢复)》,原作品未被覆盖') }}>恢复到新作品</button></td></tr>))}</tbody></table>
      <div className="callout warn sm mt"><AlertTriangle size={14} /><div>校验未通过的备份不会覆盖现有作品。损坏时原作品与其他备份保持不变;可选择其他备份或另存路径。</div></div>
    </Modal>
  )
}

/* X02 */
export function EvidenceDrawer() {
  const { ui, close, observer, viewChapter, go } = useApp()
  const ev = ui.evidence
  const blocked = observer !== '作者' && ev.chapter > viewChapter
  const secret = observer !== '作者' && /叛逃|暗投|暗中效力|黑铁令牌/.test(ev.quote) && viewChapter < 16
  return (
    <Drawer title="原文证据" sub={`${ev.ref} · 视角:${observer}`} onClose={() => close('evidence')}
      footer={<><button className="btn" onClick={() => close('evidence')}>返回</button><button className="btn primary" onClick={() => { close('evidence'); go('C03') }}>跳转到来源</button></>}>
      {blocked || secret ? (
        <div className="callout bad"><ShieldAlert size={15} /><div>当前视角在第 {viewChapter} 章还不能看到这段内容,摘录已隐藏。</div></div>
      ) : (
        <>
          <dl className="kv"><dt>对象</dt><dd>{ev.title}</dd><dt>来源</dt><dd>{ev.ref} · 版本 r17</dd><dt>状态</dt><dd><Badge tone="green">有效</Badge></dd></dl>
          <p className="muted sm" style={{ margin: '14px 0 6px' }}>上文</p>
          <p className="quote sm" style={{ opacity: .6 }}>……雾港的夜向来不安静,栈桥上的绳索在风里一下一下磨着木桩。</p>
          <p className="muted sm" style={{ margin: '10px 0 6px' }}>命中段落</p>
          <p className="quote"><mark className="ev">{ev.quote}</mark></p>
          <p className="muted sm" style={{ margin: '10px 0 6px' }}>下文</p>
          <p className="quote sm" style={{ opacity: .6 }}>……无人应声。沈砚把灯拨亮了一分。</p>
          <p className="sm muted mt">找不到段落时会标记为失效,并提供重新绑定。</p>
        </>)}
    </Drawer>
  )
}

/* M02 */
export function FinalizeDrawer() {
  const { close, facts, setFacts, paras, versions, setChapterStatus, chapterStatus, rejected, go, showToast } = useApp()
  const pending = facts.filter((f: any) => f.status === 'pending')
  const [text, setText] = useState(true)
  const [on, setOn] = useState<Record<string, boolean>>({})
  const chosen = (id: string) => on[id] ?? true
  const submit = () => {
    setFacts(facts.map((f: any) => (f.status === 'pending' && chosen(f.id) ? { ...f, status: 'confirmed' } : f)))
    if (text) setChapterStatus('定稿')
    close('finalize')
    showToast(text ? '已定稿并确认所选事实,前情摘要与图谱已更新' : '已确认所选事实,正文仍为草稿')
  }
  return (
    <Drawer title="定稿与事实确认" sub="第 12 章 · 正文与事实分别确认" onClose={() => close('finalize')} width={460}
      footer={<><button className="btn" onClick={() => close('finalize')}>稍后处理</button><button className="btn primary" onClick={submit}>提交确认</button></>}>
      <label className="check fact"><input type="checkbox" checked={text} onChange={(e) => setText(e.target.checked)} /><div><b>正文修订</b><div className="sm muted">将第 12 章标记为定稿 · 基于 {versions[0]?.id} · {paras.join('').length} 字。没有可用模型时也可手动定稿。</div></div></label>
      <h5 style={{ fontFamily: 'var(--sans)', margin: '16px 0 8px' }}>候选事实({pending.length})</h5>
      {pending.length === 0 && <p className="muted sm">没有待确认的事实。</p>}
      {pending.map((f: any) => (
        <label key={f.id} className="check fact"><input type="checkbox" checked={chosen(f.id)} onChange={() => setOn({ ...on, [f.id]: !chosen(f.id) })} /><div><div>{f.text}</div><div className="xs muted">证据:{f.source}</div></div></label>))}
      {rejected.length > 0 && (<><h5 style={{ fontFamily: 'var(--sans)', margin: '16px 0 8px' }}>已拒绝的推断</h5>{rejected.map((r: any) => <div key={r.id} className="fact inferred sm"><Badge tone="red">已拒绝</Badge><span>{r.text}(不会写入人物档案)</span></div>)}</>)}
      <div className="callout info sm mt">待复核章节:第 13 章(依赖“陆遥未现身”)。提交后更新“前情摘要”与“关系图谱”。当前状态:{chapterStatus}。</div>
    </Drawer>
  )
}
