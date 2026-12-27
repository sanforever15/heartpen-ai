import { useEffect, useState } from 'react'
import { Empty } from './ui'

const reader=(window as any).go?.main?.Reader

export function Reader(){
  const [books,setBooks]=useState([])
  const [book,open]=useState('')
  const [sections,list]=useState([])
  const [id,choose]=useState('')
  const [chapter,setChapter]=useState<any>()
  const [notice,tell]=useState('')
  const [tick,refresh]=useState(0)
  const [reason,setReason]=useState('')
  useEffect(()=>{reader.RecoveryReason().then(setReason).catch(e=>tell(String(e)))},[])
  useEffect(()=>{
    let live=true
    reader.ListProjects().then(rows=>{if(live)setBooks(reason?rows:rows.filter(b=>b.status==='在写'))}).catch(e=>tell(String(e)))
    return ()=>{live=false}
  },[tick,reason])
  useEffect(()=>{
    let live=true
    if(book) reader.ListSections(book).then(rows=>{if(live)list(rows)}).catch(e=>tell(String(e)))
    return ()=>{live=false}
  },[book,tick])
  useEffect(()=>{
    let live=true
    setChapter(undefined)
    if(book && id)reader.ReadChapter(book,id).then(c=>{if(live)setChapter(c)}).catch(e=>tell(String(e)))
    return ()=>{live=false}
  },[book,id,tick])
  return <div className="app">
    <nav className="nav" aria-label="作品书架">
      <div className="brand"><span className="seal">心</span><div><b>心笔AI</b><small>只读窗口</small></div></div>
      <ul>{books.map(b=><li key={b.id}><button className={book===b.id?'on':''} onClick={()=>{if(b.status==='异常'){tell(b.summary);return}if(book===b.id)return;open(b.id);choose(b.lastId);tell('');list([])}}>{b.title}</button></li>)}</ul>
    </nav>
    <div className="main">
      <header className="topbar">
        <span>{reason?'只读恢复 · 原库保持不变':'另一个窗口正在写作，此处只显示已保存的正文。'}</span>
        <div className="row gap">
          <button className="btn" onClick={()=>{refresh(tick+1);tell('')}}>刷新</button>
          {reason&&<button className="btn" onClick={()=>reader.PickFolder().then(ok=>{if(ok){open('');choose('');list([]);setBooks([]);tell('');refresh(tick+1)}}).catch(e=>tell(String(e)))}>选择作品目录</button>}
          {reason&&book&&<button className="btn" onClick={()=>reader.ExportProject(book,'',false).then(ok=>{if(ok)tell('全书已导出')}).catch(e=>tell(String(e)))}>导出全书</button>}
          {chapter&&<button className="btn" onClick={()=>reader.ExportProject(book,id,false).then(ok=>{if(ok)tell('本章已导出')}).catch(e=>tell(String(e)))}>导出本章</button>}
        </div>
      </header>
      {reason&&<p role="alert" className="callout warn">无法正常启动，已进入只读恢复。{reason}。请先导出可读正文，保留原库和升级快照。</p>}
      {notice&&<p className="callout warn" role="status">{notice}</p>}
      {book?<div className="desk no-chat" style={{flex:1}}>
        <aside className="tree">{sections.map(s=><button className={s.id===id?'on':''} key={s.id} onClick={()=>choose(s.id)}>{s.title}</button>)}</aside>
        {chapter&&<main className="ed-scroll"><article className="page-sheet">
          <h2 className="ed-title">{chapter.title}</h2>
          <div className="ed-body" style={{fontSize:18,lineHeight:2,whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{chapter.blocks.map(b=><p key={b.id}>{b.text}</p>)}</div>
        </article></main>}
      </div>:<Empty title="选择作品阅读" desc={reason?'可从其他作品目录只读打开，或在正常启动后从备份恢复为新作品。':'需要编辑时，请回到最先打开的心笔AI窗口。'}/>}
    </div>
  </div>
}
