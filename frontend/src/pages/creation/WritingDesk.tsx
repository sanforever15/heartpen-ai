import { useEffect, useRef, useState } from 'react'
import { Plus, PanelRight, PanelLeft, History } from 'lucide-react'
import { Modal } from '../../ui'
import { useApp } from '../../store'
import { api } from '../../desktop'
import { DesktopChatPanel } from '../ai/Chat'

function ChapterPicker({close}:{close:()=>void}){
  const {sections,chapter,switchChapter,busy,viewChapter}=useApp()
  const [query,setQuery]=useState('')
  const [active,setActive]=useState(viewChapter-1)
  const selected=useRef<HTMLButtonElement>(null)
  const key=query.normalize('NFKC').trim().toLowerCase()
  const terms=key.split(/\s+/)
  const number=/^\d+$/.test(key)?Number(key):null
  const matches=sections.map((_,i)=>i).filter(i=>{
    if(number!==null)return i+1===number
    if(!key)return true
    const s=sections[i]
    const text=[s.volume,s.title,s.outline].join(' ').normalize('NFKC').toLowerCase()
    return terms.every(term=>text.includes(term))
  })
  useEffect(()=>{selected.current?.scrollIntoView({block:'nearest'})},[active,query])
  const jump=(i:number)=>{
    if(busy||!sections[i])return
    if(sections[i].id===chapter.id)close()
    else switchChapter(sections[i].id)
  }
  return <Modal title="跳转章节" onClose={close}>
    <input className="input" type="search" role="combobox" aria-label="搜索章节" aria-controls="chapter-results"
      aria-expanded="true" aria-autocomplete="list" aria-activedescendant={matches.length?'chapter-option-'+active:undefined}
      placeholder="输入目录序号，或用空格组合卷名、章名、章纲" value={query} readOnly={busy}
      onChange={e=>{setQuery(e.target.value);setActive(e.target.value.trim()?0:viewChapter-1)}}
      onKeyDown={e=>{
        if(e.nativeEvent.isComposing){e.stopPropagation();return}
        if(!matches.length||busy)return
        if(e.key==='Enter')jump(matches[active])
        else if(e.key==='ArrowDown')setActive(Math.min(active+1,matches.length-1))
        else if(e.key==='ArrowUp')setActive(Math.max(active-1,0))
        else return
        e.preventDefault()
      }}/>
    <p className="sm muted mt-sm" role="status">{matches.length?'共 '+matches.length+' 章 · ↑ ↓ 选择 · 回车跳转':'没有匹配章节，请检查关键词或输入 1 至 '+sections.length+' 的目录序号'}</p>
    <div id="chapter-results" role="listbox" aria-label="匹配章节" className="side-list mt-sm" style={{maxHeight:'45vh',overflowY:'auto'}}>
      {matches.map((i,n)=>{
        const s=sections[i]
        return <button key={s.id} id={'chapter-option-'+n} ref={n===active?selected:null} type="button"
          role="option" aria-selected={n===active} tabIndex={-1} disabled={busy} className={n===active?'on':''} onClick={()=>jump(i)}>
          <span className="sm muted">{i+1}</span>
          <span className="grow" style={{overflowWrap:'anywhere'}}>{s.volume&&<span className="muted">{s.volume} · </span>}{s.title}</span>
          <span className="sm muted">{s.id===chapter.id?'当前章':s.progress}</span>
        </button>
      })}
    </div>
  </Modal>
}

export function DesktopWritingDesk(){
  const {book,sections,chapter,paras,edit,manual,go,run,flush,busy,composing,showToast,setSel,focus,setFocus,switchChapter,viewChapter,editor:input}=useApp()
  const [chat,toggle]=useState(true)
  const [tree,fold]=useState(true)
  const [picking,pick]=useState(false)
  const current=useRef<HTMLButtonElement>(null)
  const jumpButton=useRef<HTMLButtonElement>(null)
  useEffect(()=>{current.current?.scrollIntoView({block:'nearest'})},[chapter.id,tree])
  const [exporting,send]=useState(false)
  const [scope,range]=useState('one')
  const [first,from]=useState(chapter.id)
  const [last,to]=useState(chapter.id)
  const [md,markdown]=useState(false)
  const text=paras.join('\n')
  const [preedit,setPreedit]=useState<string|null>(null)
  useEffect(()=>{
    const el=input.current
    if(picking)pick(false)
    if(focus)return
    let live=true
    api.GetCursor(book,chapter.id).then(mark=>{
      if(!live||mark.version!==chapter.version||el.value!==text||document.activeElement===el)return
      el.setSelectionRange(mark.start,mark.end)
      select(el)
    }).catch(showToast).finally(()=>{
      if(live&&picking&&(document.activeElement===document.body||document.activeElement===jumpButton.current))el.focus()
    })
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
        <button ref={s.id===chapter.id?current:null} aria-current={s.id===chapter.id?'page':undefined} className={s.id===chapter.id?'on':''} onClick={()=>switchChapter(s.id)}>{s.title}</button>
      </div>)}
    </aside>}
    <section className="editor-wrap" onKeyDown={e=>{
      if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='g'){
        e.preventDefault()
        if(!busy&&!composing.current&&!e.nativeEvent.isComposing)pick(true)
      }
    }}>
      <div className="ed-tool">
        <button className="icon-btn tree-toggle" aria-label="切换目录" onClick={()=>fold(!tree)}><PanelLeft size={16}/></button>
        <button ref={jumpButton} className="btn sm" disabled={busy} aria-keyshortcuts="Control+G" title="跳转章节（Ctrl+G）" onClick={()=>pick(true)}>跳转章节</button>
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
      <footer className="ed-status wrap">
        <span className="grow">本章 {Array.from(text.replace(/\s/g,'')).length} 字 · Ctrl + S 保存版本</span>
        <nav aria-label="章节导航" className="row gap-sm">
          <button className="btn sm" disabled={busy||viewChapter<=1} onClick={()=>switchChapter(sections[viewChapter-2].id)}>上一章</button>
          <span aria-live="polite">{viewChapter} / {sections.length}</span>
          <button className="btn sm" disabled={busy||viewChapter>=sections.length} onClick={()=>switchChapter(sections[viewChapter].id)}>下一章</button>
        </nav>
      </footer>
    </section>
    {chat&&<DesktopChatPanel/>}
    {picking&&<ChapterPicker close={()=>pick(false)}/>}
    {exporting&&<Modal title="导出正文" onClose={()=>send(false)} footer={<button className="btn primary" onClick={()=>run(async()=>{await flush();if(await (scope==='range'?api.ExportRange(book,first,last,md):api.ExportProject(book,scope==='all'?'':chapter.id,md))){send(false);showToast('已导出正文')}})}>选择保存位置</button>}>
      <label className="label">导出范围<select className="select" value={scope} onChange={e=>range(e.target.value)}><option value="one">当前章</option><option value="range">连续章节</option><option value="all">全书</option></select></label>
      {scope==='range'&&['起始章','结束章'].map((label,i)=><label className="label" key={label}>{label}<select className="select" value={i?last:first} onChange={e=>(i?to:from)(e.target.value)}>{sections.map((s,j)=><option key={s.id} value={s.id}>{j+1} · {s.title}</option>)}</select></label>)}
      <label><input type="checkbox" checked={md} onChange={e=>markdown(e.target.checked)}/>使用 Markdown 格式（默认 TXT）</label>
    </Modal>}
  </div>
}
