import { useEffect, useState } from 'react'
import { Plus, DatabaseBackup, PanelRight, PanelLeft, History } from 'lucide-react'
import { Badge, Empty, Modal, PageHead, Tabs, Toggle } from '../ui'
import { useApp } from '../store'
import { api, type Block } from '../desktop'
import { NewBook } from './creation'
import { DesktopChatPanel } from './desktopAI'

export function DesktopCreation(){
  const {page}=useApp()
  return page==='C01'?<Shelf/>:page==='C03'?<Desk/>:page==='C04'?<Outline/>:<HistoryView/>
}

function Shelf(){
  const {books,run,openBook,refresh,showToast}=useApp()
  const [tab,tabTo]=useState('在写')
  const [q,search]=useState('')
  const [edit,setEdit]=useState(null)
  const [purge,ask]=useState(null)
  const [name,type]=useState('')
  const [importing,choose]=useState(false)
  const [backup,back]=useState(false)
  const [report,setReport]=useState('')
  const [mode,filter]=useState('')
  const list=books.filter(p=>p.title.includes(q)&&(!mode||p.mode===mode)&&(p.status===tab||(tab==='在写'&&p.status==='异常')))
  const change=(p,status)=>run(async()=>{await api.SetProjectStatus(p.id,status);await refresh()})
  return <>
    <PageHead title="作品书架" desc="作品保存在这台电脑。可随时导出正文，或备份整部作品。" actions={<>
      <button className="btn" onClick={()=>{setReport('');back(true)}}><DatabaseBackup size={15}/>备份与恢复</button>
      <button className="btn" onClick={()=>choose(true)}>导入旧稿</button>
      <button className="btn primary" onClick={()=>setEdit({})}><Plus size={15}/>新建作品</button></>}/>
    <div className="row sp gap">
      <Tabs items={['在写','归档','回收站'].map(s=>[s,s])} value={tab} onChange={tabTo}/>
      <div className="row gap">
        <input className="input" aria-label="搜索书名" placeholder="搜索书名" value={q} onChange={e=>search(e.target.value)}/>
        <select className="select" aria-label="篇幅" value={mode} onChange={e=>filter(e.target.value)}><option value="">全部篇幅</option><option>短篇</option><option>中长篇</option><option>长篇</option></select>
      </div>
    </div>
    {!list.length && <Empty title={books.length?'这里暂无作品':'写下第一部作品'} desc="可以从空白一章开始，也可以导入已有的 TXT 或 Markdown 手稿。" action={!books.length&&<button className="btn primary" onClick={()=>setEdit({})}>开始创作</button>}/>}
    <div className="grid ga mt" style={{gridTemplateColumns:'repeat(auto-fill,minmax(385px,1fr))'}}>
      {list.map(p=><div key={p.id} className="card book">
        <div className="cover" style={{background:'#4c6257'}}>{p.title}</div>
        <div className="info" style={{overflowWrap:'anywhere'}}>
          <div className="row sp"><h3>{p.title}</h3><Badge>{p.mode}</Badge></div>
          <p className="muted sm">{p.genre} · {p.edited}</p>
          <p className="sm">{p.summary.slice(0,100)||'暂无梗概'}</p>
          {p.target>0&&<div className="progress"><i style={{width:Math.min(p.words*100/p.target,100)+'%'}}/></div>}
          <p className="muted sm">{p.words.toLocaleString()} {p.target>0&&' / '+p.target.toLocaleString()} 字</p>
          {p.status==='异常'?<div className="row gap-sm wrap">
            <p className="sm">抢救副本可能不完整，缺少正文的章节会单独标记。</p>
            <button className="btn sm" onClick={()=>run(async()=>{if(await api.ExportReadable(p.id))showToast('已导出抢救副本，请核对缺章标记')})}>只读导出抢救副本</button>
            <button className="btn sm" onClick={()=>{setReport('');back(true)}}>从备份恢复</button>
            <button className="btn sm" onClick={()=>run(refresh)}>重试</button>
          </div>:<div className="row gap-sm wrap">
            {tab==='在写'?<>
              <button className="btn primary sm" onClick={()=>run(()=>openBook(p.id))}>继续写作</button>
              <button className="btn sm" onClick={()=>setEdit(p)}>编辑</button>
              <button className="btn sm" onClick={()=>change(p,'归档')}>归档</button>
            </>:<button className="btn sm" onClick={()=>change(p,'在写')}>还原</button>}
            {tab==='回收站'?<button className="btn danger sm" onClick={()=>run(async()=>{ask(await api.PreviewImpact(p.id));type('')})}>永久删除</button>:<button className="btn sm" onClick={()=>change(p,'回收站')}>移入回收站</button>}
          </div>}
        </div>
      </div>)}
    </div>
    {edit&&<NewBook initial={edit.id?edit:undefined} onClose={()=>setEdit(null)}/>}
    {purge&&<Modal title="永久删除作品" onClose={()=>ask(null)} footer={<button className="btn danger" disabled={name!==purge.title} onClick={()=>run(async()=>{ask(null);await api.PurgeProject(purge.id,name,purge.token);await refresh()})}>确认永久删除</button>}>
      <p className="callout warn">涉及 {purge.chapters} 章、{purge.revisions} 个修订。确认仅在两分钟内有效。</p>
      将删除作品库中的正文、版本和对话，无法撤销。独立备份、升级快照和已导出文件仍会保留。请输入书名《{purge.title}》确认。<input aria-label="确认书名" className="input mt" value={name} onChange={e=>type(e.target.value)}/>
    </Modal>}
    {importing&&<Import onClose={()=>choose(false)}/>}
    {backup&&<Modal title="备份与恢复" onClose={()=>back(false)} footer={<button className="btn primary" onClick={()=>run(async()=>{const p=await api.RestoreBackup();if(p.id){back(false);await openBook(p.id)}})}>从备份恢复为新作品</button>}>
      <p className="callout info">普通备份包含章节、修订、人物、设定、关系和记忆，最多 128 MiB。两种备份均不含模型密钥，文件未加密，请妥善保管。</p>
      <p className="sm mt">扩展备份另含书目、允许本地处理和导出的有效素材、未引用素材的已完成对话。恢复后素材须重新授权，对话仅供查阅。压缩前最多 512 MiB，单条记录最多 96 MiB。</p>
      <p role="status" className="sm mt">{report}</p>
      <button className="btn" onClick={()=>run(async()=>{const p=await api.VerifyBackup();if(p.id)showToast('备份试恢复成功，书架未变更')})}>仅校验备份</button>
      {books.filter(b=>b.status!=='异常').map(p=><div className="row gap mt wrap" key={p.id}>
        <span className="grow">{p.title}</span>
        <button className="btn" onClick={()=>run(async()=>{setReport('');if(await api.CreateBackup(p.id))showToast('普通备份已试恢复并保存')})}>普通备份</button>
        <button className="btn" onClick={()=>run(async()=>{
          setReport('')
          const result=await api.CreateExtendedBackup(p.id)
          if(result)setReport('《'+p.title+'》扩展备份已试恢复并保存。'+result)
        })}>扩展备份</button>
      </div>)}
    </Modal>}
  </>
}

function Import({onClose}){
  const {run,openBook}=useApp()
  const [title,type]=useState('')
  const [text,set]=useState('')
  const [split,divide]=useState(true)
  const [enc,encoding]=useState('UTF-8')
  const [preview,show]=useState([])
  const [error,fail]=useState('')
  useEffect(()=>{
    let live=true
    show([]);fail('')
    if(text)api.PreviewSections(text,split).then(rows=>{if(live)show(rows)}).catch(e=>{if(live)fail(String(e))})
    return ()=>{live=false}
  },[text,split])
  return <Modal title="导入旧稿" onClose={onClose} footer={<button className="btn primary" disabled={!title.trim()||!preview.length} onClick={()=>run(async()=>{const p=await api.CommitImport({title,mode:split?'长篇':'短篇'},text,split);await openBook(p.id)})}>确认导入为新作品</button>}>
    <div className="row gap"><select className="select" aria-label="文件编码" value={enc} onChange={e=>{encoding(e.target.value);set('')}}><option>UTF-8</option><option>GBK</option><option>Big5</option></select>
    <button className="btn" onClick={()=>run(async()=>{const next=await api.PreviewImport(enc);if(next&&next!==text){show([]);set(next)}})}>选择 TXT / Markdown</button></div>
    <label className="label">书名<input className="input" value={title} onChange={e=>type(e.target.value)}/></label>
    <label><input type="checkbox" checked={split} onChange={e=>{show([]);divide(e.target.checked)}}/>按“第X章”、Chapter 或 Markdown 标题分章</label>
    {error&&<p role="alert" className="callout bad">{error}</p>}
    {text&&!error&&<><p role="status" className="mt">{preview.length?`共 ${preview.length} 章 · 正文 ${preview.reduce((n,s)=>n+s.words,0).toLocaleString()} 字`:'正在核对分章…'}</p>
      <ol aria-label="分章预览" style={{maxHeight:190,overflow:'auto',paddingLeft:36}}>
        {preview.map((s,i)=><li key={i} style={{overflowWrap:'anywhere'}}>{s.title} · {s.words?s.words+' 字':'空章'}</li>)}
      </ol>
      <details><summary>查看原稿开头</summary><pre style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{text.slice(0,600)}</pre></details></>}
  </Modal>
}

function Desk(){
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

function Outline(){
  const {sections,book,run,reload,switchChapter,go,busy,showToast}=useApp()
  const [plans,updatePlans]=useState<Record<string,string>>()
  const [plan,editPlan]=useState<{key:string,title:string,body:string}>()
  const [split,preview]=useState<any>()
  useEffect(()=>{let live=true;api.ListPlans(book).then(p=>live&&updatePlans(p)).catch(showToast);return ()=>{live=false}},[book])
  const openPlan=(key:string,title:string)=>editPlan({key,title,body:plans?.[key]||''})
  const savePlan=()=>run(async()=>{
    if(!plan)return
    await api.SavePlan(book,plan.key,plan.body)
    updatePlans({...plans,[plan.key]:plan.body})
    editPlan(undefined)
  })
  const divide=(id:string)=>run(async()=>{
    const c=await api.PreviewSplit(book,id)
    if(c.blocks.length<2)throw Error('至少需要两段正文才能拆章')
    preview({...c,at:1,next:''})
  })
  const confirmSplit=()=>run(async()=>{
    await api.SplitChapter(book,split.id,split.version,split.at,split.next)
    preview(null)
    await reload()
    showToast('已拆章，原稿保留在原章历史中')
  })
  const [s,set]=useState<any>()
  const save=()=>run(async()=>{await api.SaveSection(book,s);await reload();set(null)})
  const move=(id,d)=>run(async()=>{await api.MoveSection(book,id,d);await reload()})
  const [folded,fold]=useState<string[]>([])
  return <>
    <PageHead title="大纲与目录" desc="调整章节顺序后，请重新核对设定和摘要。" actions={<button className="btn primary" onClick={()=>set({title:'',volume:'',outline:''})}>新增章节</button>}/>
    <section className="card"><div className="row sp"><h3>全书总纲</h3>
      <button className="btn sm" disabled={!plans} onClick={()=>openPlan('总纲','全书总纲')}>编辑总纲</button></div>
      <p style={{whiteSpace:'pre-wrap'}}>{plans?.['总纲']||'记录主线、转折与结局。'}</p>
      {Object.keys(plans||{}).filter(k=>k.startsWith('卷/')&&!sections.some(c=>c.volume===k.slice(2))).map(k=><button className="chip" key={k} onClick={()=>openPlan(k,k.slice(2)+' · 卷纲')}>未关联卷纲 · {k.slice(2)}</button>)}
    </section>
    {sections.map((c,i)=>{
      const levels=c.volume?c.volume.split('/'):[]
      const paths=levels.map((_,n)=>levels.slice(0,n+1).join('/'))
      const prev=sections[i-1]?.volume||''
      return <div key={c.id}>
      {paths.map((path,n)=>prev===path||prev.startsWith(path+'/')||paths.slice(0,n).some(p=>folded.includes(p))?null:
        <button className="btn ghost mt" key={path} style={{marginLeft:Math.min(n,8)*16}} aria-expanded={!folded.includes(path)} onClick={()=>fold(folded.includes(path)?folded.filter(p=>p!==path):[...folded,path])}>{folded.includes(path)?'▸':'▾'} {levels[n]}</button>)}
      {!paths.some(p=>folded.includes(p))&&<div className="card mt" style={{marginLeft:Math.min(paths.length,8)*16}}>
      <div className="row sp gap wrap"><h3>{c.title}</h3><div className="row gap wrap">
        <span className="muted">{c.words} 字</span>
        {c.volume&&<button className="btn sm" disabled={!plans} onClick={()=>openPlan('卷/'+c.volume,c.volume+' · 卷纲')}>卷纲</button>}
        <button className="btn sm" disabled={!plans} onClick={()=>openPlan('场景/'+c.id,c.title+' · 场景规划')}>场景</button>
        <button className="btn sm" onClick={()=>divide(c.id)}>拆章</button>
        <button className="btn sm" disabled={!i} onClick={()=>move(c.id,-1)}>上移</button>
        <button className="btn sm" disabled={i===sections.length-1} onClick={()=>move(c.id,1)}>下移</button>
        <button className="btn sm" onClick={()=>set(c)}>编辑</button>
        <button className="btn sm" onClick={async()=>{await switchChapter(c.id);go('C03')}}>写作</button>
      </div></div>
      <p style={{whiteSpace:'pre-wrap'}}>{c.outline}</p>
      {plans?.['场景/'+c.id]&&<p className="muted sm" style={{whiteSpace:'pre-wrap'}}>场景 · {plans['场景/'+c.id]}</p>}
    </div>}</div>})}
    {plan&&<Modal title={plan.title} onClose={()=>editPlan(undefined)} footer={<button className="btn primary" disabled={busy} onClick={savePlan}>保存规划</button>}>
      <label className="label">{plan.key.startsWith('场景/')?'逐场记录地点、出场人物、目标、冲突与结果':'记录剧情走向与关键转折'}
        <textarea className="textarea" style={{minHeight:240}} value={plan.body} onChange={e=>editPlan({...plan,body:e.target.value})}/></label>
      {plan.key.startsWith('卷/')&&<p className="muted sm">卷纲按完整卷名共享，改卷名后可在总纲下查看未关联的卷纲。</p>}
    </Modal>}
    {split&&<Modal title={'拆分《'+split.title+'》'} onClose={()=>preview(null)} footer={<button className="btn primary" disabled={busy||!split.next.trim()||split.at<1||split.at>=split.blocks.length||!Number.isInteger(split.at)} onClick={confirmSplit}>确认拆章</button>}>
      <label className="label">新章标题<input className="input" value={split.next} onChange={e=>preview({...split,next:e.target.value})}/></label>
      <label className="label">原章保留段数（共 {split.blocks.length} 段）<input className="input" type="number" min={1} max={split.blocks.length-1} value={split.at||''} onChange={e=>preview({...split,at:Number(e.target.value)})}/></label>
      <p>原章结尾 · {split.blocks[split.at-1]?.text.slice(-120)||'空段'}</p>
      <p>新章开头 · {split.blocks[split.at]?.text.slice(0,120)||'空段'}</p>
      <p className="callout warn sm">新章紧接原章。章纲、场景和证据仍留在原章，请重新核对定稿、证据和摘要。拆分前全文可在原章历史中查阅。</p>
    </Modal>}
    {s&&<Modal title={s.id?'编辑章节':'新增章节'} onClose={()=>set(null)} footer={<button className="btn primary" disabled={!s.title.trim()} onClick={save}>保存</button>}>
      <label className="label">多级目录（用 / 分层）<input className="input" placeholder="第一卷/初到江南" value={s.volume} onChange={e=>set({...s,volume:e.target.value})}/></label>
      {!s.id&&<label className="label">插入位置<select className="select" value={s.before||''} onChange={e=>set({...s,before:e.target.value})}><option value="">全书末尾</option>{sections.map(c=><option value={c.id} key={c.id}>《{c.title}》之前</option>)}</select></label>}
      <label className="label">章名<input className="input" value={s.title} onChange={e=>set({...s,title:e.target.value})}/></label>
      <label className="label">章纲<textarea className="textarea" value={s.outline} onChange={e=>set({...s,outline:e.target.value})}/></label>
    </Modal>}
  </>
}

function HistoryView(){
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

export function DesktopSettings(){
  const {prefs,setPrefs,run,close}=useApp()
  const [p,set]=useState(prefs)
  return <Modal title="偏好与隐私" onClose={()=>close('settings')} footer={<button className="btn primary" onClick={()=>run(async()=>{await api.SavePreferences(p);setPrefs(p);close('settings')})}>保存设置</button>}>
    <label className="label">字号 {p.fontSize} <input type="range" min="12" max="36" value={p.fontSize} onChange={e=>set({...p,fontSize:+e.target.value})}/></label>
    <label className="label">行距 {p.lineHeight} <input type="range" min="1" max="3" step="0.1" value={p.lineHeight} onChange={e=>set({...p,lineHeight:+e.target.value})}/></label>
    <div className="row sp mt">纯离线模式<Toggle label="纯离线模式" on={p.offline} onChange={offline=>set({...p,offline})}/></div>
    <p className="muted sm mt">启用后停止正在执行的模型请求，并阻止新的外部调用。</p>
  </Modal>
}
