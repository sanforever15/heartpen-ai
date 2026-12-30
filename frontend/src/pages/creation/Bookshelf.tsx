import { useEffect, useState } from 'react'
import { Plus, DatabaseBackup } from 'lucide-react'
import { Badge, Empty, Modal, PageHead, Tabs } from '../../ui'
import { useApp } from '../../store'
import { api } from '../../desktop'
import { NewBook } from './BookForm'

export function DesktopBookshelf(){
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
      <p className="sm mt">扩展备份另含书目、允许本地处理和导出的有效素材、未引用素材的已完成对话及其收藏指令。恢复后素材须重新授权，收藏指令可核对后复用，原回复仅供查阅。压缩前最多 512 MiB，单条记录最多 96 MiB。</p>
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
    <label><input type="checkbox" checked={split} onChange={e=>{show([]);divide(e.target.checked)}}/>按章节编号或 Markdown 标题分章</label>
    {split&&<p className="sm muted">单独的“# 书名”后紧跟多个二级章节时，按“##”分章，书名请在上方填写。其他 Markdown 手稿按首个标题的层级分章。普通编号可用空格、冒号、横线分隔标题。</p>}
    {error&&<p role="alert" className="callout bad">{error}</p>}
    {text&&!error&&<><p role="status" className="mt">{preview.length?`共 ${preview.length} 章 · 正文 ${preview.reduce((n,s)=>n+s.words,0).toLocaleString()} 字`:'正在核对分章…'}</p>
      <ol aria-label="分章预览" style={{maxHeight:190,overflow:'auto',paddingLeft:36}}>
        {preview.map((s,i)=><li key={i} style={{overflowWrap:'anywhere'}}>{s.title} · {s.words?s.words+' 字':'空章'}</li>)}
      </ol>
      <details><summary>查看原稿开头</summary><pre style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{text.slice(0,600)}</pre></details></>}
  </Modal>
}
