import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Plus, PanelRight, PanelLeft, History } from 'lucide-react'
import { Modal } from '../../ui'
import { useApp } from '../../store'
import { api, hasVisibleText } from '../../desktop'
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

type DraftMatch={chapter:string,version:number,block:string,paragraph:number,offset:number,before:string,after:string,number:number}
type MatchPage={total:number,limit:number,items:DraftMatch[],offset:number}
type ReplacementChapter={id:string,title:string,volume:string,version:number,count:number,before:string,after:string,final:boolean,excluded?:boolean,skip?:Set<number>}
const selectedCount=(c:ReplacementChapter)=>c.excluded?0:c.count-(c.skip?.size??0)
type ReplacementPreview={scope:string,query:string,value:string,stamp:string,total:number,undo?:boolean,conflict?:string,
  chapters:ReplacementChapter[],detail?:MatchPage&{chapter:ReplacementChapter}}

function DraftSearch({close,replacing}:{close:()=>void,replacing:boolean}){
  const {book,sections,sel,switchChapter,run,flush,busy}=useApp()
  const [query,setQuery]=useState<string>(()=>sel?.text&&!sel.text.includes('\n')&&Array.from(sel.text).length<=128?sel.text:'')
  const [page,setPage]=useState<MatchPage|null>(null)
  const tooLong=Array.from(query).length>128
  const valid=query.trim()&&!tooLong
  const search=(offset=0)=>{
    if(!valid||busy)return
    run(async()=>{
      setPage(null)
      await flush()
      const data=await api.SearchDrafts(book,query,offset)
      setPage({...data,offset})
    })
  }
  return <Modal title={replacing?'查找并替换':'全书正文查找'} onClose={close}>
    {replacing&&<p className="sm muted">选择一处匹配后，在正文上方输入替换文字。可逐处替换，也可预览本章或全书后批量替换。</p>}
    <div className="row gap-sm">
      <input className="input grow" type="search" aria-label="正文关键词" placeholder="输入 1 至 128 个字符" value={query} readOnly={busy}
        onFocus={e=>e.currentTarget.select()} onChange={e=>{setQuery(e.target.value);setPage(null)}}
        onKeyDown={e=>{
          if(e.nativeEvent.isComposing){e.stopPropagation();return}
          if(e.key==='Enter'){e.preventDefault();search()}
        }}/>
      <button className="btn primary" disabled={busy||!valid} onClick={()=>search()}>查找</button>
    </div>
    <div className="row gap-sm mt-sm">
      <span className="grow sm muted" role="status">{!page?(busy?'正在保存并查找…':tooLong?'关键词最多 128 个字符':'仅查找当前作品各章正文，区分大小写'):page.total?
        '第 '+(page.offset+1)+'–'+(page.offset+page.items.length)+' 处，共 '+page.total+' 处':'未找到匹配正文'}</span>
      {page&&page.total>page.limit&&<>
        <button className="btn sm" disabled={busy||!page.offset} onClick={()=>search(page.offset-page.limit)}>上一页</button>
        <button className="btn sm" disabled={busy||page.offset+page.limit>=page.total} onClick={()=>search(page.offset+page.limit)}>下一页</button>
      </>}
    </div>
    {page&&<div className="side-list mt-sm" role="group" aria-label="正文匹配结果" style={{maxHeight:'45vh',overflowY:'auto'}}>
      {page.items.map((hit,i)=>{
        const s=sections.find(s=>s.id===hit.chapter)
        return <button key={i} disabled={busy} onClick={()=>switchChapter(hit.chapter,{...hit,query,total:page.total})}>
          <span className="grow" style={{overflowWrap:'anywhere',whiteSpace:'pre-wrap'}}>
            <span className="sm muted">{s?.volume&&s.volume+' · '}{s?.title} · 第 {hit.paragraph} 段</span><br/>
            {hit.before}<mark>{query}</mark>{hit.after}
          </span>
        </button>
      })}
    </div>}
  </Modal>
}

// WebView2 选中文字后不会滚动。用同宽的副本测量自动换行后的实际高度。
function revealSelection(el:HTMLTextAreaElement){
  if(el.scrollHeight<=el.clientHeight)return
  const copy=el.cloneNode(false) as HTMLTextAreaElement
  Object.assign(copy.style,{position:'absolute',visibility:'hidden',width:el.clientWidth+'px',height:'0',minHeight:'0',overflow:'hidden'})
  copy.value=el.value.slice(0,el.selectionEnd)
  el.after(copy)
  el.scrollTop=copy.scrollHeight-el.clientHeight/2
  copy.remove()
}

export function DesktopWritingDesk(){
  const {book,sections,chapter,paras,edit,manual,go,run,flush,busy,composing,showToast,sel,setSel,focus,setFocus,switchChapter,
    stepDraft,replaceDraft,applyReplacement,saveState,viewChapter,editor:input,draft,setDraft,observer}=useApp()
  const [chat,toggle]=useState(true)
  const instruction=useRef<HTMLTextAreaElement>(null)
  const canRevise=observer==='作者'&&hasVisibleText(sel?.text??'')
  const revise=(task:string)=>{
    if(busy||composing.current||!canRevise)return
    if(draft.task!==task)setDraft({...draft,task,model:''})
    toggle(true)
    requestAnimationFrame(()=>instruction.current?.focus())
  }
  const [tree,fold]=useState(true)
  const [picking,pick]=useState(false)
  const [searching,search]=useState(false)
  const [match,setMatch]=useState<(DraftMatch&{query:string,total:number})|null>(null)
  const atMatch=match&&match.chapter===chapter.id&&match.version===chapter.version&&sel?.text===match.query&&sel.start+1===match.paragraph&&sel.from===match.offset
  const [replacement,setReplacement]=useState<string|null>(null)
  const replaceInput=useRef<HTMLInputElement>(null)
  const canReplace=atMatch&&saveState==='saved'&&!busy&&replacement&&replacement!==match.query
  const closeMatch=()=>{setMatch(null);setReplacement(null);requestAnimationFrame(()=>input.current?.focus())}
  const [preview,setPreview]=useState<ReplacementPreview|null>(null)
  const selectable=preview?.scope==='*'&&!preview.undo
  const included=preview?.chapters.filter(selectedCount)??[]
  const count=included.reduce((n,c)=>n+selectedCount(c),0)
  const choose=(change:(c:ReplacementChapter)=>ReplacementChapter)=>setPreview({...preview,chapters:preview.chapters.map(change)})
  const detail=preview?.detail
  const reviewing=detail&&preview.chapters.find(c=>c.id===detail.chapter.id)
  const toggleHit=(number:number)=>{
    const skip=new Set(reviewing.skip)
    if(skip.has(number))skip.delete(number)
    else skip.add(number)
    choose(c=>c===reviewing?{...c,skip}:c)
  }
  const reviewButton=useRef<HTMLButtonElement>(null)
  const reviewList=useRef<HTMLDivElement>(null)
  useLayoutEffect(()=>{reviewList.current?.focus()},[detail])
  const review=(c:ReplacementChapter,offset=0)=>run(async()=>{
    try{
      const data=await api.ReviewReplacement(book,c.id,preview.query,c.version,offset)
      if(data.total!==c.count)throw Error('匹配数量已变化，请重新预览')
      setPreview(current=>current===preview?{...preview,detail:{...data,chapter:c,offset}}:current)
    }catch(error){
      setPreview(current=>current===preview?{...preview,detail:undefined,conflict:String(error)}:current)
    }
  })
  const [hasBatch,setHasBatch]=useState(false)
  useEffect(()=>{
    let live=true
    setHasBatch(false)
    api.LastReplacement(book).then(data=>{if(live&&data.stamp)setHasBatch(true)}).catch(showToast)
    return ()=>{live=false}
  },[book])
  const applying=useRef(false)
  const previewUndo=()=>run(async()=>{
    await flush()
    const batch=await api.LastReplacement(book)
    if(!batch.stamp){setHasBatch(false);showToast('当前作品没有可撤销的批量替换');return}
    setPreview({...batch,undo:true})
  })
  const previewScope=(scope:string)=>run(async()=>{
    await flush()
    const data=await api.PreviewReplacement(book,scope,match.query,replacement)
    if(!data.total){showToast('所选范围内没有匹配正文');return}
    setPreview(data)
  })
  const confirmBatch=()=>run(async()=>{
    if(!count||detail||preview.conflict)return
    applying.current=true
    try{
      const partial=included.filter(c=>c.skip?.size)
      const skipped=partial.length?Object.fromEntries(partial.map(c=>[c.id,[...c.skip].sort((a,b)=>a-b)])):undefined
      const ids=skipped||included.length<preview.chapters.length?included.map(c=>c.id):undefined
      await applyReplacement(preview.scope,preview.query,preview.value,preview.stamp,!!preview.undo,ids,skipped)
      setHasBatch(!preview.undo)
      showToast((preview.undo?'已撤销替换，恢复 ':'已替换 ')+included.length+' 章，共 '+count+' 处。可在各章历史中查看')
      setPreview(null)
      closeMatch()
    }finally{applying.current=false}
  })
  // 首次显示查找导航会缩小正文视口，按布局完成后的高度定位。
  useLayoutEffect(()=>{if(match)revealSelection(input.current)},[match,replacement!==null])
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
    if(searching){search(false);return}
    if(focus.retry){
      const {version,offset,text,task,instruction}=focus.retry
      const el=input.current
      const found=version===chapter.version && text && el.value.slice(offset,offset+text.length)===text
      el.setSelectionRange(offset,found?offset+text.length:offset)
      select(el)
      el.focus()
      revealSelection(el)
      setDraft({...draft,task,text:instruction,history:false})
      showToast(found?'已选中原文，请核对指令后预览':'原选区已变化，请重新选中要'+task+'的正文')
      setFocus('')
      return
    }
    if(focus.selection){
      const el=input.current
      if(!sel||composing.current||el.value.slice(sel.offset,sel.offset+sel.text.length)!==sel.text)
        showToast('正文或选区已变化，请重新选中原文')
      else{
        el.setSelectionRange(sel.offset,sel.offset+sel.text.length)
        el.focus()
        revealSelection(el)
      }
      setFocus('')
      return
    }
    const hit=typeof focus==='string'?null:focus
    const i=chapter.blocks.findIndex(b=>b.id===(hit?.block??focus))
    if(hit&&(i<0||hit.version!==chapter.version||!paras[i].startsWith(hit.query,hit.offset)))showToast('正文已变化，请重新查找')
    else if(i<0)showToast('原段落已变化，请核对历史版本')
    else{
      if(match&&hit?.query!==match.query&&replacement!==null)setReplacement('')
      setMatch(hit)
      const start=paras.slice(0,i).join('\n').length+(i?1:0)+(hit?.offset??0)
      input.current.setSelectionRange(start,start+(hit?.query.length??paras[i].length))
      input.current.focus()
      if(!hit)revealSelection(input.current)
      select(input.current)
    }
    setFocus('')
  },[focus,searching])
  const select=(el:HTMLTextAreaElement)=>{
    const a=el.selectionStart,b=el.selectionEnd
    if(a===b){setSel(null);return}
    const start=el.value.slice(0,a).split('\n'),end=el.value.slice(0,b).split('\n')
    const text=el.value.slice(a,b)
    setSel({text,offset:a,count:Array.from(text.replace(/\s/g,'')).length,
      start:start.length-1,end:end.length-1,from:start[start.length-1].length,to:end[end.length-1].length})
  }
  return <>
    {preview&&<Modal title={preview.undo?'撤销最近一次批量替换':'批量替换预览'} onClose={()=>{if(!applying.current)setPreview(null)}}
      footer={detail?<button className="btn" onClick={()=>{
        setPreview({...preview,detail:undefined})
        requestAnimationFrame(()=>reviewButton.current?.focus())
      }}>返回章节</button>:<>
        <button className="btn" disabled={busy} onClick={()=>setPreview(null)}>取消</button>
        <button className="btn danger" disabled={busy||!count||!!preview.conflict} onClick={confirmBatch}>{busy?'正在处理…':preview.undo?'确认撤销':'确认替换'}</button>
      </>}>
      {detail&&<>
        <strong style={{overflowWrap:'anywhere'}}>{reviewing.volume&&reviewing.volume+' · '}{reviewing.title}</strong>
        <p className="sm muted mt-sm" role="status">{reviewing.excluded?'本章未勾选，返回章节勾选后可逐处选择。':'已选 '+selectedCount(reviewing)+' 处，取消勾选可保留原文。'}</p>
        <div className="row gap-sm mt-sm">
          <span className="grow sm muted" role="status">第 {detail.offset+1}–{detail.offset+detail.items.length} 处，共 {detail.total} 处</span>
          {detail.total>detail.limit&&<>
            <button className="btn sm" disabled={busy||!detail.offset} onClick={()=>review(detail.chapter,detail.offset-detail.limit)}>上一页</button>
            <button className="btn sm" disabled={busy||detail.offset+detail.limit>=detail.total} onClick={()=>review(detail.chapter,detail.offset+detail.limit)}>下一页</button>
          </>}
        </div>
        <div key={detail.offset} ref={reviewList} role="region" tabIndex={0} aria-label="章内匹配明细" style={{maxHeight:'45vh',overflowY:'auto'}}>
          {detail.items.map(hit=>{
            const keep=reviewing.excluded||reviewing.skip?.has(hit.number)
            return <label key={hit.number} className="row gap-sm mt-sm">
              <input type="checkbox" checked={!keep} disabled={busy||reviewing.excluded} aria-label={'替换第 '+hit.number+' 处'} onChange={()=>toggleHit(hit.number)}/>
              <span className="grow" style={{overflowWrap:'anywhere',whiteSpace:'pre-wrap'}}>
                <span className="sm muted">第 {hit.number} 处 · 第 {hit.paragraph} 段{keep?' · 保留原文':''}</span><br/>
                {hit.before}{keep?<mark>{preview.query}</mark>:<><del>{preview.query}</del> → <mark>{preview.value}</mark></>}{hit.after}
              </span>
            </label>
          })}
        </div>
      </>}
      <div hidden={!!detail}>
      <strong role="status">{selectable?'全书 · 已选':preview.scope==='*'?'涉及':'本章'} {included.length} 章，共 {count} 处</strong>
      {preview.conflict&&<p className="callout bad mt-sm" role="alert">{preview.conflict}</p>}
      <p className="mt-sm" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}><del>{preview.undo?preview.value:preview.query}</del> → <mark>{preview.undo?preview.query:preview.value}</mark></p>
      <p className="sm muted mt-sm">{preview.undo?'将按历史版本恢复以下章节的原文并留档。如其中任何一章已有新版本，整批撤销会停止。':'每章展示第一处原文。点“逐处核对”可保留指定位置，确认后仅替换勾选内容并留档。'}</p>
      {selectable&&<div className="row gap-sm wrap mt-sm">
        <button className="btn sm" disabled={busy||count===preview.total} title="选中全部章节和匹配位置" onClick={()=>choose(c=>({...c,excluded:false,skip:undefined}))}>全选</button>
        <button className="btn sm" disabled={busy||!count} onClick={()=>choose(c=>({...c,excluded:true}))}>清空选择</button>
        {preview.chapters.some(c=>c.final)&&<button className="btn sm" disabled={busy||!included.some(c=>c.final)} onClick={()=>choose(c=>c.final?{...c,excluded:true}:c)}>排除已定稿</button>}
        <span className="sm muted">共匹配 {preview.chapters.length} 章</span>
      </div>}
      {included.some(c=>c.final)&&<p className="callout warn mt-sm">替换前已定稿的章节需重新定稿，相关记忆需核对。</p>}
      <div style={{maxHeight:'40vh',overflowY:'auto'}} tabIndex={0} aria-label="涉及章节">
        {preview.chapters.map(c=><div className="mt-sm" key={c.id} style={{overflowWrap:'anywhere'}}>
          <div className="row gap-sm">
            <label className="row gap-sm grow">
              {selectable&&<input type="checkbox" disabled={busy} checked={!!selectedCount(c)}
                ref={el=>{if(el)el.indeterminate=selectedCount(c)>0&&selectedCount(c)<c.count}}
                onChange={()=>choose(item=>item===c?{...c,excluded:!!selectedCount(c),skip:c.skip?.size===c.count?undefined:c.skip}:item)}/>}
              <strong>{c.volume&&c.volume+' · '}{c.title} · {c.skip?.size?'已选 '+selectedCount(c)+' / ':''}{c.count} 处{c.final?' · 已定稿':''}</strong>
            </label>
            {!preview.undo&&<button className="btn sm" disabled={busy||!!preview.conflict} aria-label={'逐处核对 '+c.volume+' '+c.title}
              onClick={e=>{reviewButton.current=e.currentTarget;review(c)}}>逐处核对</button>}
          </div>
          <p className="sm" style={{whiteSpace:'pre-wrap'}}>{c.before}<mark>{preview.query}</mark>{c.after}{c.skip?.has(1)&&'（首处保留）'}</p>
        </div>)}
      </div>
      </div>
    </Modal>}
    <div className={'desk'+(tree?'':' no-tree')+(chat?'':' no-chat')} ref={el=>{if(el)el.inert=!!preview}}>
    {tree&&<aside className="tree">
      <button onClick={()=>go('C04')}>大纲与目录 <Plus size={15}/></button>
      {sections.map((s,i)=><div key={s.id}>
        {s.volume&&sections[i-1]?.volume!==s.volume&&<h5>{s.volume}</h5>}
        <button ref={s.id===chapter.id?current:null} aria-current={s.id===chapter.id?'page':undefined} className={s.id===chapter.id?'on':''} onClick={()=>switchChapter(s.id)}>{s.title}</button>
      </div>)}
    </aside>}
    <section className="editor-wrap" onKeyDown={e=>{
      const key=e.key.toLowerCase()
      if(key==='f3'&&!e.ctrlKey&&!e.metaKey&&!e.altKey){
        e.preventDefault()
        if(busy||composing.current||e.nativeEvent.isComposing)return
        if(match)stepDraft(match.query,e.shiftKey)
        else search(true)
      }else if(key==='escape'&&match&&!busy&&!composing.current&&!e.nativeEvent.isComposing){
        closeMatch()
      }else if((e.ctrlKey||e.metaKey)&&key==='h'){
        e.preventDefault()
        if(busy||composing.current||e.nativeEvent.isComposing)return
        if(replacement===null)setReplacement('')
        if(match)replaceInput.current?.focus()
        else search(true)
      }else if((e.ctrlKey||e.metaKey)&&(key==='g'||key==='f')){
        e.preventDefault()
        if(!busy&&!composing.current&&!e.nativeEvent.isComposing)(key==='g'?pick:search)(true)
      }
    }}>
      <div className="ed-tool">
        <button className="icon-btn tree-toggle" aria-label="切换目录" onClick={()=>fold(!tree)}><PanelLeft size={16}/></button>
        <button ref={jumpButton} className="btn sm" disabled={busy} aria-keyshortcuts="Control+G" title="跳转章节（Ctrl+G）" onClick={()=>pick(true)}>跳转章节</button>
        <button className="btn sm" disabled={busy} aria-keyshortcuts="Control+F Control+H" title="查找正文（Ctrl+F）或查找并替换（Ctrl+H）" onClick={()=>search(true)}>查找正文</button>
        {hasBatch&&<button className="btn sm" disabled={busy} onClick={previewUndo}>撤销批量替换</button>}
        <button className="btn sm" onClick={manual}>保存版本</button>
        <button className="btn sm" onClick={()=>go('C05')}><History size={14}/>历史</button>
        <button className="btn sm" onClick={()=>send(true)}>导出</button>
        <button className="btn sm primary" onClick={()=>go('M02')}>定稿</button>
        <button className="icon-btn" aria-label="随文对话" onClick={()=>toggle(!chat)}><PanelRight size={16}/></button>
      </div>
      {match&&<nav className="ed-tool" aria-label="正文查找导航">
        <span className="grow sm" title={match.query} style={{overflow:'hidden',textOverflow:'ellipsis',whiteSpace:'pre'}}>{match.query}</span>
        <span className="sm muted" role="status">{atMatch?match.number+' / '+match.total:'从光标查找'}</span>
        <button className="btn sm" disabled={busy} aria-keyshortcuts="Shift+F3" title="上一处（Shift+F3）" onClick={()=>stepDraft(match.query,true)}>上一处</button>
        <button className="btn sm" disabled={busy} aria-keyshortcuts="F3" title="下一处（F3）" onClick={()=>stepDraft(match.query,false)}>下一处</button>
        <button className="btn sm" disabled={busy} aria-expanded={replacement!==null} onClick={()=>setReplacement(replacement===null?'':null)}>{replacement===null?'替换':'收起替换'}</button>
        <button className="btn sm" disabled={busy} aria-keyshortcuts="Escape" title="结束查找（Esc）" onClick={closeMatch}>结束查找</button>
        {replacement!==null&&<div className="row gap-sm wrap" style={{width:'100%'}}>
          <input ref={replaceInput} className="input grow" style={{minWidth:100}} autoFocus readOnly={busy} aria-label="替换为" placeholder="替换为…" value={replacement}
            onChange={e=>setReplacement(e.target.value)}
            onKeyDown={e=>{
              if(e.key==='Enter'&&!e.nativeEvent.isComposing&&canReplace){e.preventDefault();replaceDraft(match,replacement,false)}
            }}/>
          <button className="btn sm" disabled={!canReplace} onClick={()=>replaceDraft(match,replacement,false)}>替换当前</button>
          <button className="btn sm primary" disabled={!canReplace} onClick={()=>replaceDraft(match,replacement,true)}>替换并查找下一处</button>
          <button className="btn sm" disabled={busy||!replacement||replacement===match.query} onClick={()=>previewScope(chapter.id)}>预览本章</button>
          <button className="btn sm" disabled={busy||!replacement||replacement===match.query} onClick={()=>previewScope('*')}>预览全书</button>
        </div>}
      </nav>}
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
        {canRevise?<div className="row gap-sm wrap grow" role="group" aria-label="选区创作">
          <span>已选 {sel.count} 字</span>
          <button className="btn sm" disabled={busy} onClick={()=>revise('改写')}>改写选区</button>
          <button className="btn sm" disabled={busy} onClick={()=>revise('润色')}>润色选区</button>
          <button className="btn sm ghost" disabled={busy} onClick={()=>{
            const el=input.current
            el.setSelectionRange(el.selectionEnd,el.selectionEnd)
            setSel(null)
            el.focus()
          }}>取消选区</button>
        </div>:<span className="grow">本章 {Array.from(text.replace(/\s/g,'')).length} 字 · Ctrl + S 保存版本</span>}
        <nav aria-label="章节导航" className="row gap-sm">
          <button className="btn sm" disabled={busy||viewChapter<=1} onClick={()=>switchChapter(sections[viewChapter-2].id)}>上一章</button>
          <span aria-live="polite">{viewChapter} / {sections.length}</span>
          <button className="btn sm" disabled={busy||viewChapter>=sections.length} onClick={()=>switchChapter(sections[viewChapter].id)}>下一章</button>
        </nav>
      </footer>
    </section>
    {chat&&<DesktopChatPanel instructionRef={instruction}/>}
    {picking&&<ChapterPicker close={()=>pick(false)}/>}
    {searching&&<DraftSearch replacing={replacement!==null} close={()=>{search(false);if(!match)setReplacement(null)}}/>}
    {exporting&&<Modal title="导出正文" onClose={()=>send(false)} footer={<button className="btn primary" onClick={()=>run(async()=>{await flush();if(await (scope==='range'?api.ExportRange(book,first,last,md):api.ExportProject(book,scope==='all'?'':chapter.id,md))){send(false);showToast('已导出正文')}})}>选择保存位置</button>}>
      <label className="label">导出范围<select className="select" value={scope} onChange={e=>range(e.target.value)}><option value="one">当前章</option><option value="range">连续章节</option><option value="all">全书</option></select></label>
      {scope==='range'&&['起始章','结束章'].map((label,i)=><label className="label" key={label}>{label}<select className="select" value={i?last:first} onChange={e=>(i?to:from)(e.target.value)}>{sections.map((s,j)=><option key={s.id} value={s.id}>{j+1} · {s.title}</option>)}</select></label>)}
      <label><input type="checkbox" checked={md} onChange={e=>markdown(e.target.checked)}/>使用 Markdown 格式（默认 TXT）</label>
    </Modal>}
    </div>
  </>
}
