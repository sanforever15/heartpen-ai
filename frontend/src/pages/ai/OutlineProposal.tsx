import { useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Drawer } from '../../ui'
import { pre } from './messageStyle'

type Issue={line:number,source:string,text:string,clueKey?:string,clueName?:string}

function parseProposal(text:string) {
  const chapters:{title:string,outline:string,keep:boolean}[]=[]
  if(text.trimStart().startsWith('{')){
    try {
      const obj=JSON.parse(text)
      if(typeof obj.总纲==='string' && Array.isArray(obj.章节) && obj.章节.every(c=>typeof c?.章名==='string' && typeof c?.章纲==='string')){
        for(const c of obj.章节)chapters.push({title:c.章名,outline:c.章纲,keep:true})
        return {summary:obj.总纲 as string,chapters}
      }
    } catch { /* 保留非标准输出，供作者编辑。 */ }
  }
  const summary=[]
  for(const line of text.trim().split(/\r?\n/)){
    const pair=line.match(/^([^｜|]+)[｜|](.+)$/)
    if(!pair) summary.push(line)
    else if(pair[1].trim()==='总纲') summary.push(pair[2].trim())
    else chapters.push({title:pair[1].trim(),outline:pair[2].trim(),keep:true})
  }
  return {summary:summary.join('\n'),chapters}
}

export function OutlineProposal({run,close}) {
  const {book,chapter,flush,go,showToast}=useApp()
  const [draft,set]=useState(()=>parseProposal(run.text))
  const [volume,setVolume]=useState(chapter.volume)
  const [scope,confirm]=useState('')
  const [busy,lock]=useState(false)
  const [error,fail]=useState('')
  const [issues,report]=useState<Issue[]>()
  const [clues,setClues]=useState<Issue[]>([])
  const [targets,assign]=useState<Record<string,number>>({})
  const chosen=draft.chapters.filter(c=>c.keep)
  const chapters=chosen.map(({title,outline})=>({title,outline}))
  const clueDue=Object.fromEntries(Object.entries(targets).map(([key,index])=>[key,chosen.indexOf(draft.chapters[index])+1]))
  const invalid=chosen.length>30||(!chosen.length&&!draft.summary.trim())||chosen.some(c=>!c.title.trim()||!c.outline.trim())
  function edit(index:number,patch:Partial<typeof chosen[number]>){
    report(undefined)
    if(patch.keep===false&&Object.values(targets).includes(index)){
      assign(Object.fromEntries(Object.entries(targets).filter(([,i])=>i!==index)))
      showToast('已取消该章的伏笔安排，保留原期限')
    }
    set({...draft,chapters:draft.chapters.map((c,i)=>i===index?{...c,...patch}:c)})
  }
  async function check(){
    lock(true)
    fail('')
    report(undefined)
    try{
      const results:Issue[]=await api.CheckOutline(book,chapters)
      report(results)
      const available=results.filter(m=>m.clueKey)
      setClues(available)
      const kept=Object.entries(targets).filter(([key])=>available.some(m=>m.clueKey===key))
      if(kept.length!==Object.keys(targets).length){
        assign(Object.fromEntries(kept))
        fail('部分伏笔已变化，请重新核对回收安排。')
      }
    }
    catch(e){fail(String(e))}
    finally{lock(false)}
  }
  async function save(){
    lock(true)
    fail('')
    try{
      await flush()
      const current=await api.PreviewChangeScope(book,run.id)
      if(current && scope!==current){confirm(current);return}
      await api.ApplyOutline(book,run.id,run.request.version,{summary:draft.summary,volume,chapters,clueDue},crypto.randomUUID(),current)
      close()
      showToast('规划已追加，新增 '+chapters.length+' 章')
      await go('C04')
    }catch(e){confirm('');fail(String(e))}
    finally{lock(false)}
  }
  return <Drawer title="审阅大纲与章节" width={650} onClose={()=>!busy&&close()}
    sub="总纲追加到原文末尾，选中的章节在书末创建，不改动已有正文。"
    footer={<><button className="btn" disabled={busy} onClick={close}>返回对话</button>
      <button className="btn primary" disabled={busy||invalid} onClick={save}>{scope?'核对后仍然追加':'确认追加规划'}</button></>}>
    <details><summary>查看模型原文</summary><p style={pre}>{run.text}</p></details>
    <label className="label">追加到全书总纲（清空则跳过）
      <textarea className="textarea" rows={5} value={draft.summary} onChange={e=>set({...draft,summary:e.target.value})}/>
    </label>
    <label className="label">新章节所属卷（可留空）<input className="input" value={volume} placeholder="第二卷/渡口" onChange={e=>setVolume(e.target.value)}/></label>
    <div className="row gap wrap mt"><h4 className="grow">已选 {chosen.length} 章 · 最多 30 章</h4>
      <button className="btn sm" disabled={busy} onClick={()=>{report(undefined);set({...draft,chapters:[...draft.chapters,{title:'',outline:'',keep:true}]})}}>添加一章</button>
      <button className="btn sm" disabled={busy||invalid||!chosen.length} onClick={check}>检查章纲</button>
    </div>
    <p className="sm muted mt-sm">本机核对剧情推进、事件因果、人物行为与成长、时间标记和到期伏笔，并与书末三章比对重复内容。提及伏笔不会自动回收。</p>
    <div aria-live="polite">
      {issues?.length===0&&<p className="sm mt-sm">未发现明显冲突或重复。</p>}
      {issues?.map((m,i)=><div className="callout warn mt-sm" key={i}>
        {m.line>=0&&<button className="btn sm" onClick={()=>document.getElementById('outline-'+m.line)?.focus()}>定位第 {m.line+1} 章</button>}
        {' '}<strong>{m.source}</strong> · {m.text}
      </div>)}
    </div>
    {clues.length>0&&<section className="card mt-sm">
      <h4>安排伏笔回收 · 已选 {Object.keys(targets).length} 项</h4>
      <p className="sm muted mt-sm">确认追加时仅调整预期回收章。取消勾选目标章会移除对应安排。</p>
      {clues.map(({clueKey,clueName})=>{
        const key=clueKey!
        return <label key={key} className="label">{clueName}
          <select className="select" aria-label={clueName+'预期回收章'} disabled={busy} value={targets[key]??''} onChange={e=>{
            const next={...targets}
            if(e.target.value==='')delete next[key]
            else next[key]=Number(e.target.value)
            assign(next)
          }}>
            <option value="">保留原期限</option>
            {chosen.map((c,i)=><option key={i} value={draft.chapters.indexOf(c)}>新增第 {i+1} 章 · {c.title}</option>)}
          </select>
        </label>
      })}
    </section>}
    {error&&<p className="callout bad mt" role="alert">{error}</p>}
    {!draft.chapters.length&&<p className="sm muted mt-sm">未识别到“章名｜章纲”格式。请核对上方文字，也可以手动添加章节。</p>}
    {draft.chapters.map((c,i)=><section key={i} className="card mt-sm">
      <div className="row gap"><input type="checkbox" disabled={busy} aria-label={'选用第 '+(i+1)+' 章'} checked={c.keep} onChange={e=>edit(i,{keep:e.target.checked})}/>
        {c.keep&&<span className="sm muted">第 {chosen.indexOf(c)+1} 章</span>}
        <input className="input grow" disabled={busy} aria-label={'候选章名 '+(i+1)} placeholder="章名" value={c.title} onChange={e=>edit(i,{title:e.target.value})}/>
      </div>
      <textarea className="textarea mt-sm" disabled={busy} id={c.keep?'outline-'+chosen.indexOf(c):undefined} aria-label={'候选章纲 '+(i+1)} placeholder="章纲" value={c.outline} onChange={e=>edit(i,{outline:e.target.value})}/>
    </section>)}
    {scope&&<p className="callout warn mt" role="alert">生成后创作上下文已变化，请核对总纲和章节后再确认。</p>}
  </Drawer>
}
