import { useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'

export function Final({chapter,busy,act}:any) {
  const {book,go,reload}=useApp()
  const [op]=useState(()=>crypto.randomUUID())
  const [facts,setFacts]=useState<any[]>(()=>chapter.blocks.filter(b=>b.text.trim()).map(b=>({block:b.id,name:b.text.split(/[。！？]/)[0].slice(0,100),source:b.text})))
  const patch=(i:number,k:string,v:any)=>setFacts(list=>list.map((f,j)=>i===j?{...f,[k]:v}:f))
  const picked=facts.filter(f=>f.on)
  const commit=()=>act(async()=>{
    await api.FinalizeChapter(book,{operation:op,chapter:chapter.id,version:chapter.version,facts:picked.map(f=>({block:f.block,name:f.name,read:f.read?chapter.id:''}))})
    await reload()
    go('M01')
  },'正文已定稿，已写入 '+picked.length+' 条事实')
  return <div className="grid">
    <div className="callout info">草稿版本 {chapter.version} · 以下候选摘自段首，可修改或跳过。仅勾选的事实生效，默认仅作者可见。重新定稿后，旧事实将标记为待核对。</div>
    {facts.map((f,i)=><article className="card" key={f.block}>
      <p style={{whiteSpace:'pre-wrap'}}>{f.source}</p>
      <label className="label"><input type="checkbox" checked={!!f.on} onChange={ev=>patch(i,'on',ev.target.checked)}/> 确认事实</label>
      <input className="input" aria-label={'第 '+(i+1)+' 条事实'} value={f.name} onChange={ev=>patch(i,'name',ev.target.value)}/>
      {f.on&&<label className="label"><input type="checkbox" checked={!!f.read} onChange={ev=>patch(i,'read',ev.target.checked)}/> 本章向读者披露此事实</label>}
    </article>)}
    <div className="row gap"><button className="btn" onClick={()=>go('C03')}>返回写作台</button>
      <button className="btn primary" disabled={busy||!facts.length||picked.some(f=>!f.name.trim())} onClick={commit}>确认定稿 · {picked.length} 条事实</button></div>
  </div>
}
