import { useEffect, useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Badge } from '../../ui'

export function MemoryReview({task,copy,disabled}: {task:string,copy?:(r:any)=>void,disabled?:boolean}) {
  const {book,chapter,observer,draft,setDraft,go,jump}=useApp()
  const [list,setList]=useState<any[]>([])
  const [selected,setSelected]=useState(draft.reviewTask===task?draft.review:'')
  const [error,setError]=useState('')
  const summary=task==='前情摘要'
  useEffect(()=>{
    let live=true
    api.StoryCandidates(book,chapter.id,observer,task)
      .then(rows=>{if(live)setList(rows||[])})
      .catch(err=>{if(live)setError(String(err))})
    return ()=>{live=false}
  },[book,chapter.id,chapter.version,task,observer])
  const candidate=selected?list.find(r=>r.id===selected):list[0]
  const prepare=()=>{
    const text=summary
      ? '用约 300 字提炼本章转折、人物目标变化、已揭示的事实和未解伏笔。只依据本章正文，先前摘要仅作背景。每处关键转折附原文短引，格式为第3段「原文连续短句」。'
      : '逐项检查人物动机与已知信息、天气和技能条件、行程的各段交通方式与耗时。每项先给出第3段「原文连续短句」这样的准确引文，再给设定依据、矛盾或疑问及最小修改建议。信息不足请标记为待核实。'
    setDraft({task,text,model:'',thread:'',threadScope:JSON.stringify([book,chapter.id,observer])})
    go('A01')
  }
  return <section className="card mt">
    <div className="row sp">
      <h4>{summary?'语义摘要候选':'模型复核 · 动机、天气与行程'}</h4>
      <button className="btn" onClick={prepare} disabled={disabled}>预览{task}请求</button>
    </div>
    <p className="sm muted">对话页将展示接收方、本章全文、可见设定和先前摘要，确认后才发送。只显示当前版本已完成的结果。</p>
    {error&&<p role="alert" className="err-t">{error}</p>}
    {list.length>0&&<label className="label">候选记录
      <select className="select" value={candidate?.id||''} onChange={e=>setSelected(e.target.value)}>
        {!candidate&&<option value="" disabled>原候选已失效，请重新选择</option>}
        {list.map(r=><option key={r.id} value={r.id}>{r.stamp} · {r.destination}</option>)}
      </select>
    </label>}
    {selected&&!candidate&&!error&&<p className="muted mt">所选回复不属于本章当前版本，或本章尚未定稿。</p>}
    {candidate&&<>
      <div className="mt"><Badge tone="amber">待作者核实</Badge></div>
      <p className="mt-sm" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{candidate.text}</p>
      <p className="sm muted mt">逐字匹配的原文 · {candidate.evidence?.length||0} 处。其余引文请手动核对。</p>
      <div className="tag-cloud mt-sm">{candidate.evidence?.map((e,i)=>
        <button className="btn sm" key={i} title={e.text} onClick={()=>jump(e.chapter,e.block)}>第 {chapter.blocks.findIndex(b=>b.id===e.block)+1} 段 · {e.text.slice(0,18)}</button>)}</div>
      {copy&&<button className="btn mt" disabled={disabled} onClick={()=>copy(candidate)}>填入编辑区，暂不保存</button>}
    </>}
  </section>
}
