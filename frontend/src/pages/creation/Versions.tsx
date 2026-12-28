import { useEffect, useState } from 'react'
import { Empty, Modal, PageHead } from '../../ui'
import { useApp } from '../../store'
import { api, type Block } from '../../desktop'

export function DesktopVersions(){
  const {book,chapter,run,reload,showToast}=useApp()
  const [list,set]=useState([])
  const [id,select]=useState('')
  const [blocks,fill]=useState<Block[]>([])
  const [picked,pick]=useState<number[]>([])
  const [operation,ask]=useState('')
  const current=new Map<string,number>()
  chapter.blocks.forEach((b:Block,i:number)=>current.set(b.id,i))
  const historical=new Set(blocks.map(b=>b.id))
  useEffect(()=>{
    let live=true
    set([]);fill([]);select('');ask('')
    api.ListRevisions(book,chapter.id).then(rows=>{if(live){set(rows);select(rows[0]?.id||'')}}).catch(showToast)
    return ()=>{live=false}
  },[chapter.id,chapter.version])
  useEffect(()=>{
    let live=true;pick([]);fill([]);ask('')
    if(id)api.CompareRevisions(book,chapter.id,id).then(rows=>{if(live)fill(rows)}).catch(showToast)
    return ()=>{live=false}
  },[id,chapter.id])
  return <>
    <PageHead title="版本对比与恢复" desc="左侧为历史稿，右侧为当前稿。按段落标识对照，未勾选时恢复整章。"
      actions={<button className="btn primary" disabled={!blocks.length} onClick={()=>ask(crypto.randomUUID())}>恢复{picked.length?picked.length+' 段':'整章'}</button>}/>
    {!list.length?<Empty title="尚无历史版本" desc="在写作台按 Ctrl + S 可留存当前版本。"/>:<>
      <select aria-label="历史版本" className="select" value={id} onChange={e=>select(e.target.value)}>{list.map(v=><option key={v.id} value={v.id}>{v.created} · {v.source} · {v.version}</option>)}</select>
      {blocks.map((b,i)=>{
        const j=current.get(b.id)
        const text=j===undefined?undefined:chapter.blocks[j].text
        return <div className="grid g2 card mt-sm" key={b.id} style={{whiteSpace:'pre-wrap',background:b.text!==text||i!==j?'var(--amber-soft)':undefined}}>
          <label><input type="checkbox" checked={picked.includes(i)} onChange={e=>pick(e.target.checked?[...picked,i].sort((a,b)=>a-b):picked.filter(k=>k!==i))}/> 第 {i+1} 段 · {b.text}</label>
          <p>{j===undefined?'当前稿已删除':`第 ${j+1} 段 · ${text}`}</p>
        </div>
      })}
      {chapter.blocks.map((b:Block,i:number)=>!historical.has(b.id)&&<div className="grid g2 card mt-sm" key={b.id} style={{whiteSpace:'pre-wrap',background:'var(--amber-soft)'}}>
        <span>当前稿新增</span><p>第 {i+1} 段 · {b.text}</p>
      </div>)}
    </>}
    {operation&&<Modal title="确认恢复" onClose={()=>ask('')} footer={<button className="btn primary" onClick={()=>run(async()=>{await api.RestoreRevision(book,chapter.id,chapter.version,id,picked,operation);await reload();ask('');showToast('已恢复并保留原稿')})}>生成新修订</button>}>
      恢复《{chapter.title}》的{picked.length?picked.length+' 段':'全部正文'}。当前稿将留在版本历史中。
    </Modal>}
  </>
}
