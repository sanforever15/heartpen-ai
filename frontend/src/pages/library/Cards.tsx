import { useEffect, useRef, useState } from 'react'
import { useApp } from '../../store'
import { Drawer, Empty, PageHead } from '../../ui'
import { api } from '../../desktop'
import { noteRefs, setNoteRefs } from './selection'

type Note = {id: string, title: string, evidence: string, body: string, revision:string}

export function Cards() {
  const {book,go,showToast,observer,draft} = useApp()
  const author=observer==='作者'
  const [q,setQ] = useState('')
  const [cards,setCards] = useState<Note[]>([])
  const [picked,pick] = useState<string[]>(()=>author?noteRefs(book):[])
  const [review,setReview] = useState<Note[]>()
  const [checking,setChecking] = useState(false)
  const request = useRef(0)
  const [refresh,reload] = useState(0)
  const [mode,setMode] = useState('keyword')
  const [working,workingOn] = useState(false)
  const [notice,report] = useState('')
  useEffect(() => {
    let stale = false
    report('')
    setCards([])
    workingOn(true)
    const timer = setTimeout(() => {
      const search = mode==='vector'&&q.trim()?api.VectorNotes:mode==='keyword'?api.SearchNotes:api.RankNotes
      search(book,q).catch(e=>{
        if(stale)return []
        if(mode!=='vector')throw e
        report(String(e)+'，本次已切换为字词重排。')
        return api.RankNotes(book,q)
      }).then((items:Note[]) => { if (!stale) setCards(items) })
        .catch(e=>{if(!stale)showToast(String(e))}).finally(()=>{if(!stale)workingOn(false)})
    },mode==='vector'?650:150)
    return () => {clearTimeout(timer); stale = true}
  },[book,q,mode,refresh])
  useEffect(()=>()=>{request.current++},[book])
  const readable=review && picked.filter(id=>review.some(n=>n.id===id))
  const missing=review && readable.length<picked.length
  const originalOrder=review?.map(n=>n.id).filter(id=>picked.includes(id))
  const remove=(id:string)=>pick(ids=>ids.filter(x=>x!==id))
  function move(from:number,to:number,button:HTMLButtonElement) {
    const next=[...picked]
    next.splice(to,0,...next.splice(from,1))
    pick(next)
    requestAnimationFrame(()=>{
      const target=button.disabled ? button.parentElement?.querySelector<HTMLButtonElement>('button:enabled') : button
      target?.focus()
    })
  }
  function closeReview() {
    request.current++
    setChecking(false)
    setReview(undefined)
  }
  async function checkRefs() {
    const token=++request.current
    setChecking(true)
    try {
      const valid:Note[]=await api.ReadNoteRefs(book,picked)
      if(token!==request.current)return
      const changed=review && valid.some(n=>!review.some(old=>old.id===n.id&&old.revision===n.revision))
      if(!review||valid.length!==picked.length||changed){
        setReview(valid)
        if(valid.length!==picked.length||changed)reload(i=>i+1)
        if(changed)showToast('素材授权已变化，请重新核对')
        return
      }
      setNoteRefs(book,picked)
      await go('A01')
    } catch(e){if(token===request.current)showToast(String(e))}
    finally{if(token===request.current)setChecking(false)}
  }
  return <>
    <PageHead title="素材卡检索" desc="仅展示本地许可有效的素材。加入对话后，发送前将再次核验目的地与授权。"
      actions={<><button className="btn" onClick={()=>go('L04')}>拆书分析</button>
        {author&&<button className="btn primary" disabled={checking||!picked.length&&!noteRefs(book).length} onClick={checkRefs}>核对引用（{picked.length}）</button>}</>} />
    {review&&<Drawer title="核对素材引用" width={500} sub={'已选 '+picked.length+' / 20 · 确认后更新本书作者对话的引用，不会自动发送'}
      onClose={closeReview} footer={<>
        <button className="btn ghost" disabled={checking||!picked.length} onClick={()=>pick([])}>清空选择</button>
        <button className="btn" onClick={closeReview}>继续选择</button>
        <button className="btn primary" disabled={checking||missing||!picked.length&&!noteRefs(book).length} onClick={checkRefs}>
          {picked.length?'确认引用（'+picked.length+'）':'清除引用并返回'}</button>
      </>}>
      {missing&&<div className="callout warn wrap" role="alert">部分素材已失效，请移除后再确认。
        <button className="btn sm" disabled={checking} onClick={()=>pick(readable)}>移除失效引用（{picked.length-readable.length}）</button>
      </div>}
      {picked.length>1&&<div className="row gap wrap">
        <span className="grow sm muted">发送前预览会按下方顺序排列素材。</span>
        <button className="btn sm" disabled={checking||missing||picked.every((id,i)=>id===originalOrder[i])}
          onClick={()=>pick(originalOrder)}>还原顺序</button>
      </div>}
      {['前情摘要','一致性检查'].includes(draft.task)&&<p className="callout info">当前任务不附带素材，请在对话中切换创作任务后再引用。</p>}
      {!picked.length&&<p className="muted">未选择素材卡。</p>}
      {picked.map((id,i)=>{
        const n=review.find(x=>x.id===id)
        return <div className="card mt-sm" key={id} style={{overflowWrap:'anywhere'}}>
          <div className="row gap-sm"><b className="grow">{i+1}. {n?.title||'已失效'}</b>
            {picked.length>1&&<>
              <button className="btn sm" disabled={checking||missing||i===0} aria-label={'上移第 '+(i+1)+' 张素材卡'} onClick={e=>move(i,i-1,e.currentTarget)}>上移</button>
              <button className="btn sm" disabled={checking||missing||i===picked.length-1} aria-label={'下移第 '+(i+1)+' 张素材卡'} onClick={e=>move(i,i+1,e.currentTarget)}>下移</button>
            </>}
            <button className="btn sm" disabled={checking} aria-label={'移除第 '+(i+1)+' 张素材卡'} onClick={()=>remove(id)}>移除</button></div>
          {n&&<details className="mt-sm"><summary>查看内容与证据</summary>
            <p style={{whiteSpace:'pre-wrap'}}>{n.body}</p>
            <p className="sm muted mt-sm" style={{whiteSpace:'pre-wrap'}}>{n.evidence}</p></details>}
        </div>
      })}
    </Drawer>}
    <input type="search" className="input" value={q} aria-label="搜索素材卡" placeholder="检索标题、分析方法或证据" onChange={e=>setQ(e.target.value)} />
    <div className="row gap mt-sm wrap">
      <select aria-label="检索方式" className="select" style={{width:180}} value={mode} onChange={e=>setMode(e.target.value)}>
        <option value="keyword">关键词</option><option value="terms">字词与近义词重排</option><option value="vector">中文向量模型 · BGE</option>
      </select>
      <span className="sm muted">{mode==='vector'?'仅本机计算，最多对 256 张候选卡排序，显示最相关的 20 张。':
        mode==='keyword'?'支持简繁混搜。用空格分隔多个词，同一张卡需包含全部关键词。':'支持简繁混搜，优先显示直接命中的素材卡。'}</span>
    </div>
    {notice&&<p role="status" className="callout warn mt">{notice}</p>}
    {!author&&<p role="status" className="muted mt">仅作者视角可将素材加入对话。</p>}
    {picked.length===20&&<p role="status" className="muted mt">已选满 20 张，请先移除部分素材再添加。</p>}
    {working?<p role="status" className="muted mt">正在本机检索…</p>:!cards.length ? <Empty title="暂无匹配的素材卡" desc="在拆书分析中核实并保存素材卡后可在这里检索。" /> :
      <div className="grid ga mt">{cards.map(n => <div className="card" key={n.id} style={{overflowWrap:'anywhere'}}>
        <label className="check">{author&&<input type="checkbox" disabled={checking||picked.length>=20&&!picked.includes(n.id)} checked={picked.includes(n.id)} onChange={e=>e.target.checked?pick([...picked,n.id]):remove(n.id)}/>}<b>{n.title}</b></label>
        <p className="mt-sm">{n.body}</p>
        <p className="sm muted mt-sm" style={{whiteSpace:'pre-wrap'}}>{n.evidence}</p>
      </div>)}</div>}
  </>
}
