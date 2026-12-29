import { useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Drawer } from '../../ui'
import { pre } from './messageStyle'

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
  const chosen=draft.chapters.filter(c=>c.keep)
  const invalid=chosen.length>30||(!chosen.length&&!draft.summary.trim())||chosen.some(c=>!c.title.trim()||!c.outline.trim())
  function edit(index:number,patch:Partial<typeof chosen[number]>){
    set({...draft,chapters:draft.chapters.map((c,i)=>i===index?{...c,...patch}:c)})
  }
  async function save(){
    lock(true)
    fail('')
    try{
      await flush()
      const current=await api.PreviewChangeScope(book,run.id)
      if(current && scope!==current){confirm(current);return}
      const chapters=chosen.map(({title,outline})=>({title,outline}))
      await api.ApplyOutline(book,run.id,run.request.version,{summary:draft.summary,volume,chapters},crypto.randomUUID(),current)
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
    <div className="row sp mt"><h4>已选 {chosen.length} 章 · 最多 30 章</h4>
      <button className="btn sm" onClick={()=>set({...draft,chapters:[...draft.chapters,{title:'',outline:'',keep:true}]})}>添加一章</button>
    </div>
    {!draft.chapters.length&&<p className="sm muted mt-sm">未识别到“章名｜章纲”格式。请核对上方文字，也可以手动添加章节。</p>}
    {draft.chapters.map((c,i)=><section key={i} className="card mt-sm">
      <div className="row gap"><input type="checkbox" aria-label={'选用第 '+(i+1)+' 章'} checked={c.keep} onChange={e=>edit(i,{keep:e.target.checked})}/>
        <input className="input grow" aria-label={'候选章名 '+(i+1)} placeholder="章名" value={c.title} onChange={e=>edit(i,{title:e.target.value})}/>
      </div>
      <textarea className="textarea mt-sm" aria-label={'候选章纲 '+(i+1)} placeholder="章纲" value={c.outline} onChange={e=>edit(i,{outline:e.target.value})}/>
    </section>)}
    {scope&&<p className="callout warn mt" role="alert">生成后创作上下文已变化，请核对总纲和章节后再确认。</p>}
    {error&&<p className="callout bad mt" role="alert">{error}</p>}
  </Drawer>
}
