import { useEffect, useState } from 'react'
import { useApp } from '../../store'
import { Empty, PageHead } from '../../ui'
import { api } from '../../desktop'
import { noteRefs, setNoteRefs } from './selection'

type Note = {id: string, title: string, evidence: string, body: string}

export function Cards() {
  const {book,go,showToast} = useApp()
  const [q,setQ] = useState('')
  const [cards,setCards] = useState<Note[]>([])
  const [picked,pick] = useState<string[]>([])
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
  },[book,q,mode])
  const add = () => {
    const ids = [...new Set([...noteRefs(book),...picked])]
    if (ids.length > 20) return showToast('每次对话最多引用 20 张素材卡')
    setNoteRefs(book,ids)
    go('A01')
  }
  return <>
    <PageHead title="素材卡检索" desc="仅展示本地许可有效的素材。加入对话后，发送前将再次核验目的地与授权。"
      actions={<><button className="btn" onClick={()=>go('L04')}>拆书分析</button><button className="btn primary" disabled={!picked.length} onClick={add}>加入本次对话（{picked.length}）</button></>} />
    <input type="search" className="input" value={q} aria-label="搜索素材卡" placeholder="检索标题、分析方法或证据" onChange={e=>setQ(e.target.value)} />
    <div className="row gap mt-sm wrap">
      <select aria-label="检索方式" className="select" style={{width:180}} value={mode} onChange={e=>setMode(e.target.value)}>
        <option value="keyword">关键词</option><option value="terms">字词与近义词重排</option><option value="vector">中文向量模型 · BGE</option>
      </select>
      <span className="sm muted">{mode==='vector'?'仅本机计算，最多对 256 张候选卡排序，显示最相关的 20 张。':
        mode==='keyword'?'支持简繁混搜。用空格分隔多个词，同一张卡需包含全部关键词。':'支持简繁混搜，优先显示直接命中的素材卡。'}</span>
    </div>
    {notice&&<p role="status" className="callout warn mt">{notice}</p>}
    {working?<p role="status" className="muted mt">正在本机检索…</p>:!cards.length ? <Empty title="暂无匹配的素材卡" desc="在拆书分析中核实并保存素材卡后可在这里检索。" /> :
      <div className="grid ga mt">{cards.map(n => <div className="card" key={n.id} style={{overflowWrap:'anywhere'}}>
        <label className="check"><input type="checkbox" checked={picked.includes(n.id)} onChange={e=>pick(e.target.checked?[...picked,n.id]:picked.filter(id=>id!==n.id))}/><b>{n.title}</b></label>
        <p className="mt-sm">{n.body}</p>
        <p className="sm muted mt-sm" style={{whiteSpace:'pre-wrap'}}>{n.evidence}</p>
      </div>)}</div>}
  </>
}
