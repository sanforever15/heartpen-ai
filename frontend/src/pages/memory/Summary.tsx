import { useEffect, useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Badge, Modal } from '../../ui'
import { choices } from '../shared/storyOptions'
import { MemoryReview } from './MemoryReview'

export function FactSearch({evidence,position}){
  const {book,chapter,observer,showToast}=useApp()
  const [query,type]=useState('')
  const [hits,setHits]=useState<any[]>(null)
  useEffect(()=>{
    setHits(null)
    if(!query.trim())return
    let live=true
    const timer=setTimeout(()=>api.FindFacts(book,chapter.id,observer,query)
      .then(rows=>{if(live)setHits(rows)}).catch(e=>{if(live)showToast(e)}),240)
    return ()=>{live=false;clearTimeout(timer)}
  },[book,chapter.id,observer,query])
  return <section className="card" style={{marginBottom:14}}>
    <div className="row gap"><h4>查找已确认事实</h4>
      <input className="input grow" type="search" value={query} onChange={e=>type(e.target.value)} maxLength={120}
        placeholder="例如，陆遥何时离开宗门？" aria-label="查找已确认事实"/>
    </div>
    <p className="sm muted mt-sm">{hits?.length===0?'未找到已确认的相关事实。':'只查询当前章节和视角能看到的事实，最多显示五条。'}</p>
    {hits?.map(f=><div className="row gap mt-sm" key={f.id}>
      <Badge>{position(f.from)}</Badge><p className="grow">{f.name}</p>
      {observer==='作者'&&f.block&&<button className="btn sm" onClick={()=>evidence(f)}>原文证据</button>}
    </div>)}
  </section>
}
export function Summary({summary,people,busy:saving,act}:any){
  const {book,chapter,observer,sections,jump,showToast}=useApp()
  const [s,set]=useState(summary)
  const author=observer==='作者'
  const [target,setTarget]=useState(observer)
  const [checking,check]=useState(false)
  const [existing,review]=useState<typeof summary>(null)
  const busy=saving||checking
  const changed=s.text!==summary.text||s.locked!==summary.locked||!!s.runId
  function save(snapshot:string,confirmLocked=false){
    review(null)
    return act(()=>api.SaveSummary(book,{...s,observer:target,revision:s.current,snapshot,confirmLocked}))
  }
  async function prepare(){
    check(true)
    try{
      const current=await api.GetSummary(book,chapter.id,target)
      if(current.current!==s.current)return showToast('本章定稿已变化，请保留编辑内容并重新核对定稿')
      if(current.locked||(target==='作者'?current.snapshot!==s.snapshot:current.snapshot)){
        review(current)
      }else await save(current.snapshot)
    }catch(e){showToast(String(e))}
    finally{check(false)}
  }
  return <>
    {author&&s.pending?.length>0&&<details className="callout warn" style={{marginBottom:14}}>
      <summary>有 {s.pending.length} 章作者摘要已停用 · 查看受影响章节</summary>
      <p className="sm mt-sm">选择章节重新定稿或重建。锁定稿需核对后确认保存，受限视角的摘要需另行确认。</p>
      <div className="tag-cloud mt-sm">{s.pending.map(job=><button key={job.chapter} className="btn sm"
        disabled={busy||changed||job.chapter===chapter.id} onClick={()=>jump(job.chapter)}>
        第 {sections.findIndex(x=>x.id===job.chapter)+1} 章 · {job.state}
      </button>)}</div>
    </details>}
    <article className="card">
    <div className="row sp"><h4>本章前情</h4><Badge tone={s.stale?'amber':'green'}>{s.stale?'内容过期 · 已停用':s.current?'已定稿':'尚未定稿'}</Badge></div>
    {s.revision&&<p className="muted sm">来源修订 {s.revision.slice(0,8)} · {s.updated} UTC</p>}
    {author?<>
      <textarea className="textarea mt" rows={8} readOnly={busy} aria-label="前情摘要" value={s.text} onChange={ev=>set({...s,text:ev.target.value})} placeholder="定稿后自动摘录本章，可在此手动修订。"/>
      {s.runId&&<p className="callout warn mt-sm">模型候选尚未保存。核实正文与引文后，再确认写入作者摘要。</p>}
      <div className="tag-cloud mt">
        <label><input type="checkbox" disabled={busy} checked={s.locked} onChange={ev=>set({...s,locked:ev.target.checked})}/> 锁定摘要</label>
        <label>保存至 <select className="select" disabled={busy||!!s.runId} style={{width:160}} value={target} onChange={ev=>setTarget(ev.target.value)}><option>作者</option><option>读者</option>{choices(people)}</select></label>
        <button className="btn" disabled={busy||changed||s.locked||!s.current} onClick={()=>act(()=>api.RebuildSummary(book,chapter.id,s.snapshot),'已从正文重新摘录')}>离线重建</button>
        {changed&&<button className="btn" disabled={busy} onClick={()=>set(summary)}>还原编辑区</button>}
        <button className="btn primary" disabled={busy||!s.current||!s.text.trim()} onClick={prepare}>确认保存</button>
      </div>
      {target!=='作者'&&<p className="callout warn mt">请先删除未披露的情节。保存后，此摘要将用于所选视角的模型请求。</p>}
      {existing&&<Modal title="核对摘要" onClose={()=>review(null)} footer={<>
        <button className="btn" onClick={()=>review(null)}>返回编辑</button>
        <button className="btn primary" onClick={()=>save(existing.snapshot,existing.locked)}>
          {s.locked?'覆盖并锁定':existing.locked?'覆盖并解除锁定':'确认覆盖'}
        </button>
      </>}>
        <p className="callout warn">{people.find(p=>p.id===target)?.name||target}视角的摘要{existing.locked?'已锁定':target==='作者'?'已变化':'已存在'}，请核对后再覆盖。</p>
        <h4 className="mt">现有摘要</h4>
        <p style={{whiteSpace:'pre-wrap'}}>{existing.text||(existing.stale?'摘要已停用，内容不可见':'暂无摘要')}</p>
        <h4 className="mt">待保存摘要</h4>
        <p style={{whiteSpace:'pre-wrap'}}>{s.text}</p>
      </Modal>}
    </>:<p className="mt" style={{whiteSpace:'pre-wrap'}}>{s.text||'当前视角暂无可用摘要'}</p>}
  </article>
    {author&&s.current&&<>
      {changed&&<p className="muted sm mt">请先保存或还原正在编辑的摘要，再生成或填入其他候选。</p>}
      <MemoryReview task="前情摘要" disabled={busy||changed} copy={!s.locked?r=>{setTarget('作者');set({...s,text:r.text,runId:r.id})}:undefined}/>
    </>}
  </>
}
