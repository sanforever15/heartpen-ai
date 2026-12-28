import { useEffect, useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Modal, PageHead, Toggle } from '../../ui'
import { money } from './useModels'

export function DesktopCosts() {
  const { showToast } = useApp()
  const [data, set] = useState<any>()
  const [names, setNames] = useState({})
  const [bill, selectBill] = useState<any>()
  const [amount, setAmount] = useState('')
  const [saving, setSaving] = useState(false)
  const fail = e => showToast(String(e))
  async function reconcile() {
    setSaving(true)
    try {
      await api.ReconcileUsage(bill.id, bill.currency, Number(amount))
      selectBill(null)
      showToast('已记录实付金额')
      const account = await api.QueryUsage()
      set(old => ({ ...old, rows: account.rows }))
    } catch (e) { fail(e) }
    finally { setSaving(false) }
  }
  useEffect(() => {
    api.QueryUsage().then(set).catch(fail)
    api.ListProjects().then(rows => setNames(Object.fromEntries(rows.map(p => [p.id, p.title])))).catch(fail)
  }, [])
  if (!data) return <p>正在读取账单…</p>
  return <>
    <PageHead title="费用和预算" desc="按本月请求和自填单价估算，实际金额以厂商账单为准。待核对请求保留预留额。" actions={<button className="btn" onClick={() => api.QueryUsage().then(set).catch(fail)}>刷新</button>} />
    <div className="grid g2">{['CNY', 'USD'].map(cur => {
      const b = data.budgets[cur]
      const rows = data.rows.filter(r => r.currency === cur)
      const update = patch => set({ ...data, budgets: { ...data.budgets, [cur]: { ...b, ...patch } } })
      return <div className="card" key={cur}><h4>{cur} · 本月</h4>
        {['人工核对', '已回执', '预留', '待核对'].map(status => {
          const group = rows.filter(r => (r.paid == null ? r.status : '人工核对') === status)
          return <p key={status} className="row sp sm mt-sm">{status} · {group.length} 笔<b>{group.some(r => r.paid == null && r.cost == null) ? '费用未知' : money(group.reduce((n, r) => n + (r.paid ?? r.cost), 0), cur)}</b></p>
        })}
        <div className="row gap wrap mt"><label className="sm">月限额 <input type="number" min={0} className="input" style={{ width: 100 }} value={b.amount} onChange={e => update({ amount: e.target.value })} /></label>
          硬预算<Toggle label={cur + '硬预算'} on={b.hard} onChange={hard => update({ hard })} />
          <button className="btn sm primary" disabled={b.amount === ''} onClick={() => api.SetBudget(cur, Number(b.amount), b.hard).then(() => showToast('已保存预算')).catch(fail)}>保存</button>
        </div>
      </div>
    })}</div>
    <p className="sm muted mt">开启硬预算后，超额、单价未知或当月存在无法估价的请求时会阻止调用。</p>
    <table className="t mt"><thead><tr>{['日期', '作品', '通道', '任务', '输入 / 输出', '原始状态', '估价', '实付'].map(x => <th key={x}>{x}</th>)}</tr></thead>
      <tbody>{data.rows.map(r => <tr key={r.id}><td>{r.stamp}</td><td>{names[r.project] || '—'}</td><td>{r.provider}</td><td>{r.task}</td><td>{r.input} / {r.output}</td><td>{r.status}</td><td>{money(r.cost, r.currency)}</td>
        <td>{r.paid != null ? <>{money(r.paid, r.currency)}<div className="muted sm">人工核对 · {r.checked}</div></> : r.status === '预留' ? '—' :
          <button className="btn sm" onClick={() => { selectBill(r); setAmount('') }}>核对账单</button>}</td>
      </tr>)}</tbody>
    </table>
    {bill && <Modal title="核对厂商账单" onClose={() => !saving && selectBill(null)} footer={
      <button className="btn primary" disabled={saving || !amount || !(Number(amount)>=0 && Number(amount)<=1e9)} onClick={reconcile}>确认实付金额</button>}>
      <p>{bill.stamp} · {bill.provider} · {bill.task} · {names[bill.project] || '—'}</p>
      <p className="sm muted mt">本地请求编号 {bill.id} · 估价 {money(bill.cost, bill.currency)}</p>
      <label className="label mt">厂商实付金额（{bill.currency}）
        <input className="input" type="number" min="0" max="1000000000" step="any" required disabled={saving} value={amount} onChange={e => setAmount(e.target.value)} />
      </label>
      <p className="callout warn mt">请按厂商账单填写，确认未收费时才填 0。每笔仅能核对一次，硬预算将按实付金额计算。</p>
    </Modal>}
  </>
}
