import { useState } from 'react'
import { useApp } from '../../store'
import { CategoryFilter, EntryList } from '../shared/EntryList'
import { phases } from '../shared/storyOptions'

export function overdue(entry,number,current) {
  return entry.status==='已确认'&&!entry.stale&&entry.due&&number(entry.due)<number(current)&&['埋设','推进'].includes(entry.phase||'埋设')
}

export function Clues({nodes,search,matches,card,number}) {
  const {observer,chapter}=useApp()
  const [category,setCategory]=useState('')
  const options=observer==='作者'?[...phases,'已逾期']:phases
  const entries=nodes.filter(e=>e.kind==='伏笔'&&matches(e)&&
    (category==='已逾期'?overdue(e,number,chapter.id):!category||category===e.phase))
  return <>
    <div className="tag-cloud mt">
      {search}
      <CategoryFilter options={options} value={category} onChange={setCategory}/>
    </div>
    <EntryList entries={entries} card={card}/>
  </>
}
