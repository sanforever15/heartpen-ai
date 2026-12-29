import { useEffect, useMemo, useState } from 'react'
import { Badge, Modal, PageHead } from '../../ui'
import { useApp } from '../../store'
import { api } from '../../desktop'

// 用场景中的 Markdown 清单保存章节任务，按原行号勾选，保留同名任务和其他文本。
const taskLine = /^- \[([ xX])\] +(.+?)\s*$/

export function DesktopOutline(){
  const {sections,book,project,run,reload,switchChapter,go,busy,showToast,observer,draft,setDraft}=useApp()
  const [plans,updatePlans]=useState<Record<string,string>>()
  const [plan,editPlan]=useState<{key:string,title:string,body:string,task:string}>()
  const [filter,setFilter]=useState('全部章节')
  const [query,search]=useState('')
  const [split,preview]=useState<any>()
  useEffect(()=>{let live=true;api.ListPlans(book).then(p=>live&&updatePlans(p)).catch(showToast);return ()=>{live=false}},[book])
  const openPlan=(key:string,title:string)=>editPlan({key,title,body:plans?.[key]||'',task:''})
  const persist=async(key:string,body:string)=>{
    await api.SavePlanAt(book,key,plans?.[key]||'',body)
    updatePlans({...plans,[key]:body.trim()?body:''})
  }
  const savePlan=()=>run(async()=>{
    if(!plan)return
    const task=plan.task.trim()
    await persist(plan.key,task ? plan.body+(plan.body&&!plan.body.endsWith('\n')?'\n':'')+'- [ ] '+task : plan.body)
    editPlan(undefined)
  })
  const {rows,totals}=useMemo(()=>{
    const totals=new Map<string,{words:number,count:number,final:number,tasks:number,done:number}>()
    const rows=sections.map((c,i)=>{
      const key='场景/'+c.id
      const lines=(plans?.[key]||'').split('\n')
      const tasks=lines.flatMap((line,index)=>{
        const match=taskLine.exec(line)
        return match?.[2].trim()?[{index,text:match[2],done:match[1]!==' '}]:[]
      })
      const levels=c.volume?c.volume.split('/'):[]
      const paths=levels.map((_,n)=>levels.slice(0,n+1).join('/'))
      const done=tasks.filter(t=>t.done).length
      for(const path of ['',...paths]){
        const sum=totals.get(path)||{words:0,count:0,final:0,tasks:0,done:0}
        sum.words+=c.words
        sum.count++
        if(c.progress==='已定稿')sum.final++
        sum.tasks+=tasks.length
        sum.done+=done
        totals.set(path,sum)
      }
      return {c,i,key,paths,levels,tasks,lines,done,scene:lines.filter(line=>!taskLine.test(line)).join('\n').trim()}
    })
    return {rows,totals}
  },[sections,plans])
  const all=totals.get('')
  const term=query.trim().toLowerCase()
  const visible=rows.filter(({c,key,done,tasks})=>
    (filter==='全部章节'||filter===c.progress||filter==='缺章纲'&&!c.outline.trim()||filter==='有待办'&&done<tasks.length)&&
    (!term||[c.title,c.volume,c.outline,plans?.[key]].some(v=>v?.toLowerCase().includes(term))))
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
    <PageHead title="大纲与目录" desc="调整章节顺序后，请重新核对设定和摘要。" actions={<>
      {observer==='作者'&&<button className="btn" disabled={busy} onClick={()=>{setDraft({...draft,task:'大纲规划',model:''});go('A01')}}>AI 规划大纲</button>}
      <button className="btn primary" onClick={()=>set({title:'',volume:'',outline:''})}>新增章节</button>
    </>}/>
    {all&&<section className="card" style={{marginBottom:14}}>
      <div className="row gap wrap sp">
        <h3>创作进度</h3><span>{all.words.toLocaleString()} 字{project.target>0?' / 目标 '+project.target.toLocaleString()+' 字':''}</span>
        <span>定稿 {all.final} / {all.count} 章</span>
        <span>任务完成 {all.done} / {all.tasks}</span>
      </div>
      {project.target>0&&<progress className="mt-sm" aria-label="全书字数进度" value={all.words} max={project.target} style={{width:'100%',height:9,accentColor:'var(--jade)'}}/>}
    </section>}
    <section className="card"><div className="row sp"><h3>全书总纲</h3>
      <button className="btn sm" disabled={!plans} onClick={()=>openPlan('总纲','全书总纲')}>编辑总纲</button></div>
      <p style={{whiteSpace:'pre-wrap'}}>{plans?.['总纲']||'记录主线、转折与结局。'}</p>
      {Object.keys(plans||{}).filter(k=>plans[k]&&k.startsWith('卷/')&&!totals.has(k.slice(2))).map(k=><button className="chip" key={k} onClick={()=>openPlan(k,k.slice(2)+' · 卷纲')}>未关联卷纲 · {k.slice(2)}</button>)}
    </section>
    <div className="row gap mt wrap">
      <input type="search" className="input grow" aria-label="搜索目录" placeholder="搜索卷名、章名、章纲、场景或任务" value={query} onChange={e=>{search(e.target.value);fold([])}}/>
      <select className="select" aria-label="章节筛选" value={filter} onChange={e=>{setFilter(e.target.value);fold([])}}>
        {['全部章节','有待办','缺章纲','未动笔','写作中','已定稿','待重新定稿'].map(x=><option key={x}>{x}</option>)}
      </select>
      <span role="status" className="muted sm">{visible.length} 章</span>
    </div>
    {visible.map(({c,i,key,paths,levels,tasks,lines,scene},index)=>{
      const prev=visible[index-1]?.c.volume||''
      return <div key={c.id}>
      {paths.map((path,n)=>{
        if(prev===path||prev.startsWith(path+'/')||paths.slice(0,n).some(p=>folded.includes(p)))return null
        const sum=totals.get(path)!
        return <div key={path} className="mt" style={{marginLeft:Math.min(n,8)*16}}>
          <div className="row gap wrap">
            <button className="btn ghost" aria-expanded={!folded.includes(path)} onClick={()=>fold(folded.includes(path)?folded.filter(p=>p!==path):[...folded,path])}>{folded.includes(path)?'▸':'▾'} {levels[n]}</button>
            <span className="muted sm grow">{sum.words.toLocaleString()} 字 · 定稿 {sum.final}/{sum.count} 章 · 任务 {sum.done}/{sum.tasks}</span>
            <button className="btn sm" disabled={!plans} onClick={()=>openPlan('卷/'+path,path+' · 卷纲')}>编辑卷纲</button>
          </div>
          {!folded.includes(path)&&plans?.['卷/'+path]&&<p className="sm mt-sm" style={{whiteSpace:'pre-wrap'}}>{plans['卷/'+path]}</p>}
        </div>
      })}
      {!paths.some(p=>folded.includes(p))&&<div className="card mt" style={{marginLeft:Math.min(paths.length,8)*16}}>
      <div className="row sp gap wrap"><h3>{c.title}</h3><div className="row gap wrap">
        <span className="muted">{c.words} 字</span>
        <Badge tone={c.progress==='已定稿'?'green':c.progress==='待重新定稿'?'amber':'gray'}>{c.progress}</Badge>
        <button className="btn sm" disabled={!plans||busy} onClick={()=>openPlan(key,c.title+' · 场景与任务')}>场景与任务</button>
        <button className="btn sm" onClick={()=>divide(c.id)}>拆章</button>
        <button className="btn sm" disabled={!i||visible.length!==sections.length} onClick={()=>move(c.id,-1)}>上移</button>
        <button className="btn sm" disabled={i===sections.length-1||visible.length!==sections.length} onClick={()=>move(c.id,1)}>下移</button>
        <button className="btn sm" onClick={()=>set(c)}>编辑</button>
        <button className="btn sm" onClick={async()=>{await switchChapter(c.id);go('C03')}}>写作</button>
      </div></div>
      <p style={{whiteSpace:'pre-wrap'}}>{c.outline}</p>
      {scene&&<p className="muted sm" style={{whiteSpace:'pre-wrap'}}>场景 · {scene}</p>}
      {tasks.map(t=><label className="check mt-sm" key={t.index}>
        <input type="checkbox" checked={t.done} disabled={busy} onChange={()=>run(async()=>{
          const next=lines.slice()
          next[t.index]=next[t.index].replace(/^- \[[ xX]\]/,t.done?'- [ ]':'- [x]')
          await persist(key,next.join('\n'))
        })}/>
        {t.done?<del className="muted">{t.text}</del>:t.text}
      </label>)}
    </div>}</div>})}
    {plan&&<Modal title={plan.title} onClose={()=>editPlan(undefined)} footer={<button className="btn primary" disabled={busy} onClick={savePlan}>保存规划</button>}>
      <label className="label">{plan.key.startsWith('场景/')?'逐场记录地点、出场人物、目标、冲突与结果':'记录剧情走向与关键转折'}
        <textarea className="textarea" style={{minHeight:240}} value={plan.body} onChange={e=>editPlan({...plan,body:e.target.value})}/></label>
      {plan.key.startsWith('场景/')&&<>
        <label className="label">新增章节任务<input className="input" placeholder="例如，交代船票的来历" value={plan.task} onChange={e=>editPlan({...plan,task:e.target.value})}/></label>
        <p className="sm muted">保存后可在目录勾选。也可在上方每行写一条「- [ ] 待办」或「- [x] 已完成」。开启规划引用时，场景和任务将一并发送给模型。</p>
      </>}
      {plan.key.startsWith('卷/')&&<p className="muted sm">本卷及下级章节共享卷纲。改卷名后可在总纲下查看未关联的卷纲。</p>}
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
