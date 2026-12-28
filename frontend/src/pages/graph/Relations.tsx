import { useMemo, useState } from 'react'
import { useApp } from '../../store'
import { Empty } from '../../ui'
import { layers, choices } from '../shared/storyOptions'
import { Canvas } from './Canvas'

export function Relations({nodes,edges,limited,filter,setFilter,search,setQuery,limit,setLimit,offset,setOffset,card,setEdit}) {
  const {page,go,observer}=useApp()
  const author=observer==='作者'
  const [zoom,setZoom] = useState(1)
  const centers=useMemo(()=>choices(nodes),[nodes])
  const view=limited?.nodes||[]
  const endpoints=new Set(edges.flatMap(e=>[e.left,e.right]))
  const graphEntries=[...edges,...view.filter(n=>!endpoints.has(n.id))]
  return <>
      <div className="tag-cloud">{search}
        <select className="select" style={{width:155}} aria-label="中心节点" value={filter.center} onChange={ev=>setFilter({...filter,center:ev.target.value})}><option value="">全部节点</option>{centers}</select>
        {filter.center&&<button className="btn" onClick={()=>setFilter({...filter,depth:3-filter.depth})}>展开 {filter.depth} 层</button>}
        {layers.map(l=><label className="chip" key={l}><input type="checkbox" checked={filter.layers.includes(l)} onChange={ev=>setFilter({...filter,layers:ev.target.checked?[...filter.layers,l]:filter.layers.filter(x=>x!==l)})}/>{l}</label>)}
      </div>
      <p className="sm muted mt-sm">未勾选时显示全部图层 · 按名称选择中心人物或地点</p>
      <div className="tag-cloud mt-sm">
        <span role="status">共 {limited.total} 项关系及独立节点</span>
        <select className="select" aria-label="图谱每页条数" style={{width:130}} value={limit} onChange={ev=>{setOffset(0);setLimit(Number(ev.target.value))}}>
          <option value={40}>每页 40 项</option><option value={100}>每页 100 项</option>
        </select>
        <button className="btn sm" disabled={!offset} onClick={()=>setOffset(offset-limit)}>上一页</button>
        <span>{offset/limit+1} / {Math.max(1,Math.ceil(limited.total/limit))}</span>
        <button className="btn sm" disabled={offset+limit>=limited.total} onClick={()=>setOffset(offset+limit)}>下一页</button>
        <button className="btn sm" onClick={()=>{setQuery('');setFilter({center:'',depth:1,layers:[]})}}>清除筛选</button>
      </div>
      {!nodes.length?<Empty title="暂无可见节点" desc="请先建立人物、地点或势力。" action={author&&<button className="btn" onClick={()=>go('H01')}>人物名册</button>}/>:
        !view.length?<Empty title="没有匹配的记录"/>:
        page==='G01'?<Canvas nodes={view} edges={edges} select={setEdit} zoom={zoom} setZoom={setZoom}/>:
        <div className="grid ga mt">{graphEntries.map(card)}</div>}
  </>
}
