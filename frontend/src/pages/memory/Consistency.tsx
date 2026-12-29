import { useApp } from '../../store'
import { MemoryReview } from './MemoryReview'

export function Consistency({issues,nodes,edges,setProof,position,setEdit,label,tick}) {
  const {observer,chapter,jump}=useApp()
  const author=observer==='作者'
  const c=chapter.id
  return <div className="grid">
      <div className="callout info">{author?'离线核对来源、人物行为底线、势力归属、伏笔期限、技能习得、晴雨克制和同句行程。在人物档案另起一行写“行为底线：不说谎、绝不弃船”。定稿时用“沈砚出生地=云城”记录事实，同名事实值变化时可对照两处原文。用“【北境】第十天”标注独立时间线，倒叙由你判断。':'受限视角不读取原文，请切换至作者视角核对。'}</div>
      {author&&issues.length===0&&<p className="muted">离线核对未发现上述问题。</p>}
      {issues.map((issue,i)=>{
        const refs=[issue.entry,...(issue.related||[])].map(id=>[...nodes,...edges].find(x=>x.id===id)).filter(Boolean)
        return <div key={i} className="card"><h4>{issue.reason}</h4>
          {issue.text&&<p className="mt-sm">本章原文 · <mark className="ev">{issue.text}</mark></p>}
          {issue.evidence?.map((ev,j)=><div className="mt-sm" key={j}>
            <button className="btn sm" onClick={()=>setProof(ev)}>{position(ev.chapter)} · {ev.stale?'历史原文':'原文证据'}</button> {ev.text}
          </div>)}
          <div className="tag-cloud mt">{issue.block&&<button className="btn sm" onClick={()=>jump(c,issue.block)}>核对本章</button>}
            {refs.map(e=><div key={e.id} className="tag-cloud">
              <button className="btn sm" onClick={()=>setEdit(e)}>查看设定 · {label(e)}</button>
            </div>)}
          </div></div>
      })}
      {author&&<MemoryReview key={tick} task="一致性检查"/>}
  </div>
}
