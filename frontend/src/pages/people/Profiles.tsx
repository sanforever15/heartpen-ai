import { useState } from 'react'
import { useApp } from '../../store'
import { CategoryFilter, EntryList } from '../shared/EntryList'
import { choices } from '../shared/storyOptions'
import { Growth } from './Growth'

export function Profiles({people,search,matches,card,number,position,setProof,tick}) {
  const {page}=useApp()
  const [person,setPerson]=useState('')
  const [category,setCategory]=useState('')
  const selected=person||people[0]?.id
  const entries=page==='H01'
    ? people.filter(e=>(!category||e.status===category)&&matches(e))
    : people.filter(e=>e.id===selected)
  return <>
    <div className="tag-cloud mt">
      {page==='H01'?<>
        {search}
        <CategoryFilter options={['已确认','草案','归档']} value={category} onChange={setCategory}/>
      </>:<select className="select" aria-label="选择人物" style={{width:200}} value={selected||''} onChange={ev=>setPerson(ev.target.value)}>{choices(people)}</select>}
    </div>
    {page==='H03'&&people.length>0?<Growth {...{selected,position,number,setProof,tick}}/>:<EntryList entries={entries} card={card}/>}
  </>
}
