import { useEffect, useMemo, useState } from 'react'
import { Plus } from 'lucide-react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Badge, Empty, Modal, PageHead, Tabs } from '../../ui'
import { choices } from './storyOptions'
import { EntryForm } from './EntryForm'
import { WorldSettings } from '../world/Settings'
import { Clues, overdue } from '../memory/Clues'
import { Profiles } from '../people/Profiles'
import { MergeDialogs } from '../people/MergeDialogs'
import { Final } from '../memory/Finalize'
import { FactSearch, Summary } from '../memory/Summary'
import { Consistency } from '../memory/Consistency'
import { Relations } from '../graph/Relations'

const pages = {
  W01:'世界设定总览', W03:'世界历史', W04:'世界地图', W05:'力量体系',
  H01:'人物名册', H02:'人物档案', H03:'经历与成长对比', G01:'关系图谱', G04:'关系列表',
  M01:'前情摘要', M02:'定稿与事实确认', M03:'伏笔追踪', M04:'一致性检查'
}

export function DesktopStory() {
  const { book, chapter, observer, page } = useApp()
  return chapter && book ? <Story key={[book,chapter.id,observer,page[0]==='G'?'G':page].join('/')} /> : <Empty title="请先打开作品" />
}

function Story() {
  const { page, go, book, chapter, sections, jump, observer, setObserver, showToast, flush } = useApp()
  const c = chapter.id
  const author = observer === '作者'
  const [data,setData] = useState<any>()
  const [error,setError] = useState('')
  const [tick,refresh] = useState(0)
  const [busy,setBusy] = useState(false)
  const [edit,setEdit] = useState<any>()
  const [proof,setProof] = useState<any>()
  const [merge,setMerge] = useState<any>()
  const [undo,setUndo] = useState<any>()
  const [query,setQuery] = useState('')
  const [limit,setLimit]=useState(40)
  const [offset,setOffset] = useState(0)
  const [filter,updateFilter] = useState({center:'',layers:[] as string[],depth:1})
  const setFilter=(value:typeof filter)=>{setOffset(0);updateFilter(value)}
  const graph = page[0] === 'G'
  const number = (id:string) => sections.findIndex(s=>s.id===id)+1
  const position = (id:string) => id ? '第 '+number(id)+' 章' : '未设置'
  useEffect(()=>{
    let live = true
    setError('')
    async function read() {
      await flush()
      const first=graph&&!offset&&!query.trim()&&!filter.center&&!filter.layers.length
      const [full, limited, summary, map, issues, current] = await Promise.all([
        !graph ? api.QueryGraph(book,c,observer,{}) : data?.tick===tick ? data.full : first ? undefined : api.GraphChoices(book,c,observer).then(nodes=>({nodes,edges:[]})),
        graph ? api.QueryGraphPage(book,c,observer,filter,query,offset,limit) : undefined,
        page==='M01' && api.GetSummary(book,c,observer),
        page==='W04' && api.GetMap(book,c,observer),
        page==='M04' && api.ReviewMemory(book,c,observer),
        author && (graph&&data?.tick===tick ? data.current : api.ReadChapter(book,c))
      ])
      if(live&&graph&&offset>0&&offset>=limited.total){setOffset(0);return}
      if(live) setData({full:full??{nodes:limited.choices||[],edges:[]}, limited, summary, map, issues, current, tick})
    }
    read().catch(e=>live&&setError(String(e)))
    return ()=>{live=false}
  },[tick,filter,offset,limit,graph?query:''])
  async function act(fn:()=>Promise<any>, text='已保存') {
    if(busy)return
    setBusy(true)
    try {
      await fn()
      setEdit(null);setMerge(null)
      refresh(n=>n+1)
      showToast(text)
    }catch(e){showToast(String(e))}
    finally{setBusy(false)}
  }
  const nodes:any[]=data?.full.nodes||[]
  const edges:any[]=data?.limited?.edges||data?.full.edges||[]
  const people=useMemo(()=>nodes.filter(e=>e.kind==='人物'),[nodes])
  const observerOptions=useMemo(()=>choices(people),[people])
  const names=new Map(nodes.map(n=>[n.id,n.name]))
  const name=(id:string)=>names.get(id)||''
  const label=(e:any)=>e.left ? [name(e.left),e.both?'↔':'→',name(e.right),'·',e.name].join(' ') : e.name
  const open=(kind:string,extra={})=>setEdit({kind,name:'',status:'已确认',from:c,layer:'人际',phase:'埋设',x:50,y:50,...extra})
  const evidence=async (e:any)=>{
    try{setProof(await api.GetEvidence(book,c,observer,e.id))}
    catch(err){showToast(String(err))}
  }
  const addKind=({W01:'地点',W03:'事件',W04:'地点',W05:'技能',H01:'人物',H02:'人物',H03:'人物',G01:'关系',G04:'关系',M03:'伏笔'})[page]
  const create=author&&addKind&&<button className="btn primary" onClick={()=>open(addKind)}><Plus size={14}/>新建{page==='W01'?'设定':addKind}</button>
  const toolbar=<div className="tag-cloud">
    <select className="select" style={{width:165}} value={observer} aria-label="观察者" onChange={e=>setObserver(e.target.value)}>
      <option>作者</option><option>读者</option>{observerOptions}
      {!['作者','读者'].includes(observer)&&!name(observer)&&<option value={observer}>人物视角</option>}
    </select>
    {graph&&<Tabs items={[['G01','画布'],['G04','列表']]} value={page} onChange={go}/>}
    {author&&page==='W04'&&<button className="btn" onClick={()=>open('路线')}>新建路线</button>}
    {author&&page==='M01'&&<button className="btn primary" onClick={()=>go('M02')}>定稿本章</button>}
    {page==='M04'&&<button className="btn" onClick={()=>refresh(t=>t+1)}>重新核对</button>}
    {create}
  </div>
  const head=<PageHead title={pages[page]} desc={position(c)+' · '+(author?chapter.title:'仅显示当前视角已知的内容')} actions={toolbar}/>
  if(error)return <>{head}<div role="alert" className="callout bad">{error}<button className="btn" onClick={()=>refresh(t=>t+1)}>重试</button></div></>
  if(!data)return <>{head}<p role="status">读取作品中…</p></>
  const links=(id:string)=>edges.filter(e=>e.left===id||e.right===id)
  const matches=(e:any)=>[label(e),e.alias,e.detail,...links(e.id).map(label)].join(' ').includes(query)
  const card=(e:any)=><article className="card hover" key={e.id} style={{overflowWrap:'anywhere'}}>
    <div className="row sp"><h4>{label(e)}</h4><Badge tone={e.stale?'red':e.status==='已确认'?'green':'amber'}>{e.stale?'待重新绑定':e.status}</Badge></div>
    <div className="muted sm">{e.kind} {e.alias} · {position(e.from)} 起 {e.to&&'至 '+position(e.to)} {e.kind==='事件'&&' · 故事顺序 '+e.order} {e.read&&' · '+position(e.read)+' 披露'}</div>
    {e.kind==='伏笔'&&<p className="mt-sm">{e.phase||'埋设'} {author&&(e.due?' · '+position(e.due)+' 预期回收':' · 未定期限')} {overdue(e,number,c)&&<Badge tone="amber">已逾期</Badge>}</p>}
    {e.kind==='路线'&&<p className="mt-sm">{e.minutes?'单程 '+e.minutes+' 分钟':'耗时未知'}</p>}
    <p className="mt-sm" style={{whiteSpace:'pre-wrap'}}>{e.detail}</p>
    {e.except&&<p className="muted sm">例外 · {e.except}</p>}
    {e.people?.length>0&&<p>{e.people.map(id=>name(id)||'已退场人物').join('、')}</p>}
    <div className="tag-cloud mt-sm">{links(e.id).map(r=><button className="chip" key={r.id} onClick={()=>setEdit(r)}>{label(r)}</button>)}</div>
    <div className="tag-cloud mt-sm">
      <button className="btn sm" onClick={()=>setEdit(e)}>{author?'编辑':'详情'}</button>
      {e.block&&<button className="btn sm" onClick={()=>evidence(e)}>原文证据</button>}
      {e.kind==='人物'&&author&&<>
        {e.status!=='归档'&&<button className="btn sm" disabled={busy} onClick={()=>act(()=>api.ArchiveCharacter(book,c,e.id),'已归档，先前章节仍可查看')}>归档</button>}
        {people.length>1&&<button className="btn sm" onClick={()=>setMerge({into:e})}>合并</button>}
        <button className="btn sm" disabled={busy} onClick={async()=>{
          try{setUndo({...await api.PreviewUndoMerge(book,e.id),into:e})}
          catch(err){showToast(String(err))}
        }}>撤销合并</button>
      </>}
      {author&&!e.left&&<button className="btn sm" onClick={()=>open('关系',{left:e.id})}>关联</button>}
    </div>
  </article>
  const search=<input className="input" style={{width:225}} placeholder="搜索名称、别名、势力或内容" aria-label="搜索" value={query} onChange={ev=>{setOffset(0);setQuery(ev.target.value)}}/>
  return <>
    {head}
    {page==='M01'&&<>
      <FactSearch evidence={evidence} position={position}/>
      <Summary key={data.tick} summary={data.summary} people={people} act={act} busy={busy||data.tick!==tick}/>
    </>}
    {page==='M02'&&(author?<Final chapter={data.current} busy={busy} act={act}/>:<Empty title="请切换到作者视角定稿"/>)}
    {page==='M04'&&<Consistency issues={data.issues} {...{nodes,edges,setProof,position,setEdit,label,tick}}/>}
    {graph&&<Relations limited={data.limited} {...{nodes,edges,filter,setFilter,search,setQuery,limit,setLimit,offset,setOffset,card,setEdit}}/>}
    {page.startsWith('W')&&<WorldSettings map={data.map} {...{nodes,edges,open,setEdit,search,matches,card,number,label,tick}}/>}
    {page.startsWith('H')&&<Profiles tick={data.tick} {...{people,search,matches,card,number,position,setProof}}/>}
    {page==='M03'&&<Clues {...{nodes,search,matches,card,number}}/>}
    {edit&&<EntryForm entry={edit} nodes={nodes} current={data.current} busy={busy} close={()=>setEdit(null)} evidence={evidence} act={act}
      focus={graph?(center:string)=>{setQuery('');setFilter({...filter,center});setEdit(null)}:null}/>}
    {(undo||merge)&&<MergeDialogs {...{merge,setMerge,undo,setUndo,people,position,busy,act}}/>}
    {proof&&<Modal title="原文证据" onClose={()=>setProof(null)} footer={<button className="btn" onClick={()=>jump(proof.chapter,proof.block)}>打开来源章节</button>}>
      <p>{position(proof.chapter)} · 修订 {proof.revision.slice(0,8)}</p>
      {proof.stale&&<div className="callout warn">该段已变更，以下为历史原文。请重新绑定。</div>}
      <p className="mt"><mark className="ev">{proof.text}</mark></p>
    </Modal>}
  </>
}
