import { useEffect, useState } from 'react'
import { Modal, PageHead } from '../../ui'
import { useApp } from '../../store'
import { api } from '../../desktop'

export function DesktopOutline(){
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
