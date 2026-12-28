import { useState } from 'react'
import { Cloud, Cpu, Plus, AlertTriangle, CheckCircle2, Loader2 } from 'lucide-react'
import { useApp } from '../../store'
import { MODELS_CONFIG, COST_ROWS } from '../../data'
import { Badge, Modal, PageHead, Toggle } from '../../ui'

const STATUS: Record<string, [string, any]> = { ok: ['已连通', 'green'], missing: ['未安装', 'red'], off: ['已禁用', 'gray'], fail: ['连接失败', 'red'] }

export function Providers() {
  const { providers, setProviders, prefs, go, showToast } = useApp()
  const [edit, setEdit] = useState<any>(null)
  const [testing, setTesting] = useState<string | null>(null)
  const test = (p: any) => { setTesting(p.id); setTimeout(() => { setTesting(null); showToast(p.status === 'missing' ? 'Codex 未检测到本机安装,请先安装后重试' : `${p.name} 连接正常(测试未使用任何正文)`) }, 900) }
  return (
    <>
      <PageHead title="厂商与连接" desc="不配置模型也可以写作。服务异常时不会自动改用其他厂商。" actions={<button className="btn primary" onClick={() => setEdit({})}><Plus size={14} />添加连接</button>} />
      {prefs.offline && <div className="callout warn" style={{ marginBottom: 12 }}><AlertTriangle size={15} />纯离线模式已开启:云端通道暂不可用。可在“偏好与隐私”中关闭。</div>}
      <div className="grid g2">
        {providers.map((p: any) => {
          const blocked = prefs.offline && p.kind === '云端'
          const [label, tone] = blocked ? ['离线中不可用', 'gray'] : STATUS[p.status]
          return (
            <div key={p.id} className="card" style={{ opacity: p.status === 'off' || blocked ? .75 : 1 }}>
              <div className="row sp"><div className="row gap"><span className="seal" style={{ background: p.kind === '云端' ? 'var(--slate)' : 'var(--jade)', boxShadow: 'none', transform: 'none' }}>{p.kind === '云端' ? <Cloud size={16} /> : <Cpu size={16} />}</span><div><h4 style={{ margin: 0 }}>{p.name}</h4><span className="xs muted">{p.kind} · 当前模型:{p.model}</span></div></div><Badge tone={tone}>{label}</Badge></div>
              <p className="sm mt-sm" style={{ color: 'var(--ink2)' }}>{p.note}</p>
              {p.channel === 'codex' && <div className="callout warn sm mt-sm">Codex 本机启动后仍可能联网,请留意外发范围。</div>}
              <p className="sm muted mt-sm">默认用途:{p.purpose}</p>
              <div className="row sp mt">
                <div className="row gap-sm"><button className="btn sm" onClick={() => test(p)} disabled={testing === p.id}>{testing === p.id ? <><Loader2 size={12} className="spin" />检测中</> : '检测连接'}</button><button className="btn sm" onClick={() => setEdit(p)}>配置</button><button className="btn sm" onClick={() => go('P03')}>选模型</button></div>
                <div className="row gap-sm sm muted">启用 <Toggle label={`启用${p.name}`} on={p.status !== 'off'} disabled={p.status === 'missing'} onChange={(v) => setProviders(providers.map((x: any) => (x.id === p.id ? { ...x, status: v ? 'ok' : 'off' } : x)))} /></div>
              </div>
            </div>)
        })}
      </div>
      {edit && <ProviderModal p={edit} onClose={() => setEdit(null)} />}
    </>
  )
}

/* P02 */
function ProviderModal({ p, onClose }: { p: any; onClose: () => void }) {
  const { providers, setProviders, showToast } = useApp()
  const [ch, setCh] = useState(p.channel || 'claude')
  const [key, setKey] = useState('')
  const [url, setUrl] = useState('')
  const [res, setRes] = useState<any>(null)
  const [busy, setBusy] = useState(false)
  const names: Record<string, string> = { claude: 'Claude', openai: 'OpenAI', compat: '兼容服务', codex: 'Codex', local: '本地模型' }
  const needKey = ['claude', 'openai', 'compat'].includes(ch)
  const run = () => {
    setBusy(true); setRes(null)
    setTimeout(() => {
      setBusy(false)
      if (ch === 'codex') return setRes({ bad: '缺少安装:未在本机检测到 Codex 命令行。请安装并登录后重试。' })
      if (ch === 'local') return setRes(url ? { models: ['qwen2.5-14b-q4'], caps: ['流式'] } : { bad: '请填写本地模型的服务地址或模型路径。' })
      if (needKey && key.length < 8) return setRes({ bad: key ? '凭据无效或登录已失效,请重新生成密钥。' : '请填写 API 密钥。' })
      if (ch === 'compat' && !url) return setRes({ bad: '兼容服务需要填写接口地址。' })
      setRes({ models: ch === 'claude' ? ['Claude Sonnet', 'Claude Haiku'] : ch === 'openai' ? ['gpt-4.1', 'gpt-4.1-mini'] : ['custom-chat'], caps: ['流式', '结构化输出'] })
    }, 900)
  }
  const save = () => {
    const np = { id: p.id || 'pv' + Date.now(), name: p.name || names[ch], kind: ['claude', 'openai', 'compat'].includes(ch) ? '云端' : '本机', channel: ch, model: res.models[0], status: 'ok', price: ch === 'local' ? 0 : ch === 'compat' ? null : 0.12, purpose: '未分配', note: '已连通 · 支持' + res.caps.join('与') }
    setProviders(p.id ? providers.map((x: any) => (x.id === p.id ? np : x)) : [...providers, np])
    onClose(); showToast('连接已保存。未经再次发送不会产生推理请求')
  }
  return (
    <Modal title={p.id ? `配置 · ${p.name}` : '添加模型连接'} onClose={onClose} footer={<><button className="btn" onClick={onClose}>取消</button><button className="btn" onClick={run} disabled={busy}>{busy ? '测试中…' : '测试连接'}</button><button className="btn primary" disabled={!res || res.bad} onClick={save}>保存连接</button></>}>
      <label className="label" style={{ marginTop: 0 }}>通道</label>
      <select className="select" value={ch} disabled={!!p.id} onChange={(e) => { setCh(e.target.value); setRes(null) }}>{Object.entries(names).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select>
      {needKey && <><label className="label">API 密钥</label><input className="input" type="password" value={key} onChange={(e) => setKey(e.target.value)} placeholder="凭据保存后将遮蔽显示" autoComplete="off" /></>}
      {(ch === 'compat' || ch === 'local') && <><label className="label">{ch === 'local' ? '服务地址 / 模型路径' : '接口地址'}</label><input className="input" value={url} onChange={(e) => setUrl(e.target.value)} placeholder={ch === 'local' ? 'http://127.0.0.1:11434' : 'https://api.example.com/v1'} /></>}
      {ch === 'codex' && <div className="callout info mt sm">Codex 通过本机命令行启动。安装状态将在测试时检测。本机启动后仍可能联网。</div>}
      <p className="sm muted mt">测试只发送固定的探测内容,不会使用你的正文。</p>
      {res?.bad && <div className="callout bad mt-sm"><AlertTriangle size={15} />{res.bad}</div>}
      {res?.models && <div className="callout ok mt-sm"><CheckCircle2 size={15} /><div>连接成功。可用模型:{res.models.join('、')}。能力:{res.caps.join('、')}。</div></div>}
    </Modal>
  )
}

/* P03 */
export function TaskModels() {
  const { providers, prefs, open, showToast } = useApp()
  const [rows, setRows] = useState(MODELS_CONFIG)
  const usable = providers.filter((p: any) => p.status === 'ok' && !(prefs.offline && p.kind === '云端'))
  const change = (i: number, m: string) => {
    const p = usable.find((x: any) => x.model === m)
    open('confirm', { title: '切换任务模型', danger: false, confirmText: '确认切换', body: <>“{rows[i].task}”将改用 <b>{m}</b>,数据发送目的地变为“{p?.name}”({p?.kind})。</>, onConfirm: () => { setRows(rows.map((r, k) => (k === i ? { ...r, model: m, cap: p?.channel === 'compat' ? '流式' : '流式 · 结构化', cap_ok: p?.channel !== 'compat' } : r))); showToast('已更新默认分配;调整后再次发送会重新预览') } })
  }
  return (
    <>
      <PageHead title="任务模型分配" desc="为构思、正文、核对、提取分别指定默认通道,也可在 A03 仅本轮切换。" />
      <table className="t"><thead><tr><th>任务</th><th>模型</th><th>能力</th><th>输出上限</th></tr></thead>
        <tbody>{rows.map((r, i) => (
          <tr key={r.task}><td><b>{r.task}</b></td>
            <td><select className="select" value={r.model} onChange={(e) => change(i, e.target.value)} aria-label={`${r.task}的模型`}>{[...new Set([r.model, ...usable.map((p: any) => p.model)])].map((m) => <option key={m}>{m}</option>)}</select></td>
            <td>{r.cap} {!r.cap_ok && <Badge tone="amber">不支持结构化输出 · 将退回文本建议</Badge>}</td><td>{r.limit}</td></tr>))}</tbody></table>
    </>
  )
}

/* P04 */
export function Costs() {
  const { budget, setBudget, showToast } = useApp()
  const used = 86.4
  const pct = Math.min(100, (used / budget.limit) * 100)
  const [lim, setLim] = useState(String(budget.limit))
  const cny = COST_ROWS.filter((r) => r.cur === 'CNY' && r.cost != null).reduce((s, r) => s + (r.cost as number), 0)
  const usd = COST_ROWS.filter((r) => r.cur === 'USD').reduce((s, r) => s + (r.cost as number), 0)
  const unknown = COST_ROWS.filter((r) => r.cost == null).length
  return (
    <>
      <PageHead title="费用和预算" desc="未知费用不会显示为零;硬预算下无法估价的请求会被阻止。不同币种分列。" />
      <div className="grid g3">
        <div className="card stat"><span className="muted sm">本月已用(CNY)</span><b>¥{used}</b><div className={`progress mt-sm ${pct > 85 ? 'bad' : pct > 60 ? 'warn' : ''}`}><i style={{ width: pct + '%' }} /></div><span className="xs muted">预算 ¥{budget.limit}</span></div>
        <div className="card stat"><span className="muted sm">近 5 日已结算</span><b>¥{cny.toFixed(2)} + ${usd.toFixed(2)}</b><span className="xs muted">人民币与美元分列,不换算</span></div>
        <div className="card stat"><span className="muted sm">未知费用请求</span><b style={{ color: unknown ? 'var(--accent)' : undefined }}>{unknown} 条</b><span className="xs muted">通道未提供单价</span></div>
      </div>
      <div className="card mt">
        <h4>预算设置</h4>
        <div className="row gap wrap mt-sm">
          <label className="sm">每月限额(¥)<input className="input" style={{ width: 110, marginLeft: 8, display: 'inline-block' }} value={lim} onChange={(e) => setLim(e.target.value)} aria-label="预算限额" /></label>
          <label className="row gap-sm sm">硬预算(超额或无法估价时阻止调用)<Toggle label="硬预算" on={budget.hard} onChange={(v) => setBudget({ ...budget, hard: v })} /></label>
          <button className="btn sm primary" onClick={() => { const n = Number(lim); if (!n || n < 0) return showToast('请填写有效的限额'); setBudget({ ...budget, limit: n }); showToast('预算已更新') }}>保存</button>
        </div>
      </div>
      <table className="t mt"><thead><tr><th>日期</th><th>作品</th><th>厂商</th><th>任务</th><th>用量(tokens)</th><th>费用</th></tr></thead>
        <tbody>{COST_ROWS.map((r, i) => <tr key={i}><td>{r.date}</td><td>{r.book}</td><td>{r.provider}</td><td>{r.task}</td><td>{r.tokens.toLocaleString()}</td><td>{r.cost == null ? <Badge tone="red">未知</Badge> : `${r.cur === 'USD' ? '$' : '¥'}${r.cost.toFixed(2)}`}</td></tr>)}</tbody></table>
      <p className="sm muted mt-sm">未结算请求:1 条(星河网关 · 一致性核对),待通道返回用量。</p>
    </>
  )
}
