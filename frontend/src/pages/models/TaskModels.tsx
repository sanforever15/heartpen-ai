import { api } from '../../desktop'
import { PageHead } from '../../ui'
import { tasks } from './useModels'

export function TaskModels({go,warning,list,defaults,busy,save,usable}) {
  return <>
    <PageHead title="任务模型分配" desc="更改默认连接会使待发送的预览失效。本轮可以在对话中单独选择其他连接。" actions={<button className="btn" onClick={() => go('P01')}>配置连接</button>} />
    {warning}
    <table className="t"><thead><tr><th>任务</th><th>默认连接与模型</th><th>接收地址</th></tr></thead>
      <tbody>{tasks.map(task => {
        const p = list.find(p => p.id === defaults[task])
        return <tr key={task}><td>{task}</td><td><select className="select" aria-label={task + '的模型'} disabled={busy} value={defaults[task] || ''} onChange={e => save(() => api.SetTaskModel(task, e.target.value), '已更新默认分配')}>
          <option value="">每次选择</option>
          {list.map(x => <option key={x.id} value={x.id} disabled={!usable.includes(x)}>{x.name} · {x.model}{!usable.includes(x) && '（不可用）'}</option>)}
        </select></td><td style={{ overflowWrap: 'anywhere' }}>{p?.url || '发送前确认'}</td></tr>
      })}</tbody>
    </table>
  </>
}
