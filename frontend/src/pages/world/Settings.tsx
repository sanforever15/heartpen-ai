import { useState } from 'react'
import { useApp } from '../../store'
import { CategoryFilter, EntryList } from '../shared/EntryList'
import { Tabs } from '../../ui'
import { worlds } from '../shared/storyOptions'
import { WorldMap } from './WorldMap'
import { Power } from './PowerSystem'

const kinds={W01:worlds,W03:['事件'],W04:['地点','路线'],W05:['技能','境界','规则']}

export function WorldSettings({map,nodes,edges,open,setEdit,search,matches,card,number,label,tick}) {
  const {page,go,observer}=useApp()
  const author=observer==='作者'
  const [category,setCategory]=useState('')
  const [order,setOrder]=useState('story')
  const list=[...nodes,...edges].filter(e=>kinds[page].includes(e.kind)&&(!category||category===e.kind)&&matches(e))
  if(page==='W03') list.sort((a,b)=>order==='story'?a.order-b.order:number(a.read)-number(b.read))
  return <>
    {page==='W04'&&<WorldMap {...{map,nodes,edges,open,setEdit}}/>}
    <div className="tag-cloud mt">
      {search}
      {page==='W01'&&<CategoryFilter options={worlds} value={category} onChange={setCategory}/>}
      {page==='W03'&&<Tabs items={[['story','故事顺序'],['read','披露章节']]} value={order} onChange={setOrder}/>}
      {page==='W05'&&author&&<button className="btn" onClick={()=>open('关系',{name:'克制',layer:'技能克制'})}>新建克制规则</button>}
      {page==='W05'&&<button className="btn" onClick={()=>go('G01')}>查看克制关系</button>}
    </div>
    {page==='W05'&&<Power key={tick} rules={edges.filter(r=>r.kind==='关系'&&r.name!=='习得'&&(r.name==='克制'||r.layer==='技能克制'))} label={label} edit={setEdit}/>}
    <EntryList entries={list} card={card}/>
  </>
}
