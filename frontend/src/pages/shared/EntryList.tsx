import { useApp } from '../../store'
import { Empty } from '../../ui'

export function CategoryFilter({options,value,onChange}) {
  return <select className="select" aria-label="筛选" style={{width:120}} value={value} onChange={ev=>onChange(ev.target.value)}>
    <option value="">全部</option>
    {options.map(k=><option key={k}>{k}</option>)}
  </select>
}

export function EntryList({entries,card}) {
  const {observer}=useApp()
  if(!entries.length) return <Empty title="没有匹配的记录" desc={observer==='作者'?'可新建记录，或调整搜索范围。':'请检查视角或章节。'}/>
  return <div className="grid ga mt">{entries.map(card)}</div>
}
