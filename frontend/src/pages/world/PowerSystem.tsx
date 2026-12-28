import { useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'

export function Power({rules,label,edit}:any){
  const {book,chapter,observer}=useApp()
  const [id,setId]=useState(rules[0]?.id)
  const [scene,setScene]=useState('')
  const [result,setResult]=useState('')
  const [busy,setBusy]=useState(false)
  const rule=rules.find(r=>r.id===id)
  if(!rule)return <p className="muted mt">暂无可用克制规则</p>
  async function check(){
    setBusy(true)
    try{
      const r=await api.CheckPower(book,chapter.id,observer,id,scene)
      setResult(r.state+' · '+r.reason)
    }catch(e){setResult(String(e))}
    finally{setBusy(false)}
  }
  return <section className="card mt">
    <div className="tag-cloud">
      <select className="select" style={{width:280}} aria-label="克制规则" disabled={busy} value={id} onChange={ev=>{setId(ev.target.value);setResult('')}}>
        {rules.map(r=><option key={r.id} value={r.id}>{label(r)}</option>)}
      </select>
      <button className="btn" onClick={()=>edit(rule)}>查看规则</button>
    </div>
    <p className="sm muted mt-sm">条件 · {rule.detail||'待补充'}　例外 · {rule.except||'未设置'}</p>
    <label className="label">场景描述<input className="input" placeholder="例如，大雨倾盆，夜间结界已开启" disabled={busy} value={scene} onChange={ev=>{setScene(ev.target.value);setResult('')}}/></label>
    <div className="tag-cloud mt-sm"><button className="btn" disabled={busy} onClick={check}>核对克制条件</button><span role="status">{result}</span></div>
  </section>
}
