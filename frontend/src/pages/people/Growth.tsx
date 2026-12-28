import { useEffect, useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'

export function Growth({selected,position,number,setProof,tick}) {
  const {book,chapter,sections,observer,jump}=useApp()
  const c=chapter.id
  const author=observer==='作者'
  const [compare,setCompare] = useState(sections[0].id)
  const [until,setUntil] = useState(c)
  const [growth,setGrowth] = useState<any>()
  useEffect(()=>{
    let live=true
    const id=selected
    if(!id)return
    setGrowth(null)
    api.CompareCharacter(book,compare,until,observer,id).then(items=>live&&setGrowth(items)).catch(e=>live&&setGrowth({error:String(e)}))
    return ()=>{live=false}
  },[selected,compare,until,tick])
  const moment=(m:any)=>m.id?<article className="card" style={{overflowWrap:'anywhere'}}>
    <h4>{m.name} {m.alias}</h4>
    <p className="muted sm">{position(m.from)} · {m.status}</p>
    <p style={{whiteSpace:'pre-wrap'}}>{m.detail}</p>
    {m.proof.block&&<button className="btn sm mt-sm" onClick={()=>setProof(m.proof)}>{m.proof.stale?'证据已失效 · 查看历史原文':'查看原文证据'}</button>}
    {m.proof.stale&&<button className="btn sm" onClick={()=>jump(m.proof.chapter,m.proof.block)}>定位来源</button>}
  </article>:<p className="muted">当前时点暂无可见记录</p>
  return <div className="grid mt">
        <div className="grid g2">
          <label>起始章<select className="select" value={compare} onChange={ev=>setCompare(ev.target.value)}>{sections.slice(0,number(until)).map(s=><option key={s.id} value={s.id}>{position(s.id)} · {author&&s.title}</option>)}</select></label>
          <label>对比章<select className="select" value={until} onChange={ev=>setUntil(ev.target.value)}>{sections.slice(number(compare)-1,number(c)).map(s=><option key={s.id} value={s.id}>{position(s.id)} · {author&&s.title}</option>)}</select></label>
        </div>
        {!growth?<p role="status">读取经历中…</p>:growth.error?<p role="alert">{growth.error}</p>:<>
          {!growth.changes.length&&<p className="muted">两个时点的档案与关系没有差异。</p>}
          {growth.changes.map(({before,after,reason})=><section key={before.id||after.id}>
            <h4>{reason}</h4>
            <div className="grid g2">{moment(before)}{moment(after)}</div>
          </section>)}
          <h3>期间关系与技能 · {growth.relations.length} 条</h3>
          {growth.relations.map(e=><div key={e.id+e.from}>{moment(e)}</div>)}
          <h3>期间经历 · {growth.events.length} 件</h3>
          {growth.events.map(e=><div key={e.id+e.from}>{moment(e)}</div>)}
        </>}
  </div>
}
