import { useEffect, useState } from 'react'
import { Plus, PanelRight, PanelLeft, History } from 'lucide-react'
import { Modal } from '../../ui'
import { useApp } from '../../store'
import { api } from '../../desktop'
import { DesktopChatPanel } from '../ai/Chat'

export function DesktopWritingDesk(){
  const {book,sections,chapter,paras,edit,manual,go,run,flush,busy,composing,showToast,setSel,focus,setFocus,switchChapter}=useApp()
  const {editor:input}=useApp()
  const [chat,toggle]=useState(true)
  const [tree,fold]=useState(true)
  const [exporting,send]=useState(false)
  const [scope,range]=useState('one')
  const [first,from]=useState(chapter.id)
  const [last,to]=useState(chapter.id)
  const [md,markdown]=useState(false)
  const text=paras.join('\n')
  const [preedit,setPreedit]=useState<string|null>(null)
  useEffect(()=>{
    const el=input.current
    if(focus)return
    let live=true
    api.GetCursor(book,chapter.id).then(mark=>{
      if(!live||mark.version!==chapter.version||el.value!==text||document.activeElement===el)return
      el.setSelectionRange(mark.start,mark.end)
      select(el)
    }).catch(showToast)
    return ()=>{live=false}
  },[book,chapter.id])
  useEffect(()=>{
    if(!focus)return
    const i=chapter.blocks.findIndex(b=>b.id===focus)
    if(i<0)showToast('原段落已变化，请核对历史版本')
    else{
      const start=paras.slice(0,i).join('\n').length+(i?1:0)
      input.current.focus()
      input.current.setSelectionRange(start,start+paras[i].length)
    }
    setFocus('')
  },[focus])
  const select=(el:HTMLTextAreaElement)=>{
    const a=el.selectionStart,b=el.selectionEnd
    if(a===b){setSel(null);return}
    const start=el.value.slice(0,a).split('\n'),end=el.value.slice(0,b).split('\n')
    setSel({text:el.value.slice(a,b),start:start.length-1,end:end.length-1,from:start[start.length-1].length,to:end[end.length-1].length})
  }
  return <div className={'desk'+(tree?'':' no-tree')+(chat?'':' no-chat')}>
    {tree&&<aside className="tree">
      <button onClick={()=>go('C04')}>大纲与目录 <Plus size={15}/></button>
      {sections.map((s,i)=><div key={s.id}>
        {s.volume&&sections[i-1]?.volume!==s.volume&&<h5>{s.volume}</h5>}
        <button className={s.id===chapter.id?'on':''} onClick={()=>switchChapter(s.id)}>{s.title}</button>
      </div>)}
    </aside>}
    <section className="editor-wrap">
      <div className="ed-tool">
        <button className="icon-btn" aria-label="切换目录" onClick={()=>fold(!tree)}><PanelLeft size={16}/></button>
        <button className="btn sm" onClick={manual}>保存版本</button>
        <button className="btn sm" onClick={()=>go('C05')}><History size={14}/>历史</button>
        <button className="btn sm" onClick={()=>send(true)}>导出</button>
        <button className="btn sm primary" onClick={()=>go('M02')}>定稿</button>
        <button className="icon-btn" aria-label="随文对话" onClick={()=>toggle(!chat)}><PanelRight size={16}/></button>
      </div>
      <div className="ed-scroll col">
        <div className="page-sheet col" style={{width:'100%',height:'100%'}}>
          <h2 className="ed-title">{chapter.title}</h2>
          <textarea ref={input} key={chapter.id} aria-label="章节正文" readOnly={busy} spellCheck={false} className="ed-body grow" style={{resize:'none',border:0,background:'transparent',minHeight:150}} placeholder="从这里开始写作…" value={preedit??text}
            onCompositionStart={()=>{composing.current=true;setSel(null)}}
            onCompositionEnd={e=>{
              composing.current=false
              setPreedit(null)
              if(e.currentTarget.value!==text)edit(e.currentTarget.value)
            }}
            onKeyDown={e=>{if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='s'){e.preventDefault();if(!composing.current)manual()}}}
            onSelect={e=>{if(!composing.current)select(e.currentTarget)}} onChange={e=>{
              if(composing.current){setPreedit(e.target.value);return}
              setSel(null)
              if(e.target.value!==text)edit(e.target.value)
            }}/>
        </div>
      </div>
      <footer className="ed-status">本章 {Array.from(text.replace(/\s/g,'')).length} 字　·　Ctrl + S 保存版本</footer>
    </section>
    {chat&&<DesktopChatPanel/>}
    {exporting&&<Modal title="导出正文" onClose={()=>send(false)} footer={<button className="btn primary" onClick={()=>run(async()=>{await flush();if(await (scope==='range'?api.ExportRange(book,first,last,md):api.ExportProject(book,scope==='all'?'':chapter.id,md))){send(false);showToast('已导出正文')}})}>选择保存位置</button>}>
      <label className="label">导出范围<select className="select" value={scope} onChange={e=>range(e.target.value)}><option value="one">当前章</option><option value="range">连续章节</option><option value="all">全书</option></select></label>
      {scope==='range'&&['起始章','结束章'].map((label,i)=><label className="label" key={label}>{label}<select className="select" value={i?last:first} onChange={e=>(i?to:from)(e.target.value)}>{sections.map((s,j)=><option key={s.id} value={s.id}>{j+1} · {s.title}</option>)}</select></label>)}
      <label><input type="checkbox" checked={md} onChange={e=>markdown(e.target.checked)}/>使用 Markdown 格式（默认 TXT）</label>
    </Modal>}
  </div>
}
