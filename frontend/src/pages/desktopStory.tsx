import { useEffect, useMemo, useState } from 'react'
import { Plus } from 'lucide-react'
import { api } from '../desktop'
import { useApp } from '../store'
import { Badge, Confirm, Drawer, Empty, Modal, PageHead, Tabs } from '../ui'

const pages = {
  W01:'世界设定总览', W03:'世界历史', W04:'世界地图', W05:'力量体系',
  H01:'人物名册', H02:'人物档案', H03:'经历与成长对比', G01:'关系图谱', G04:'关系列表',
  M01:'前情摘要', M02:'定稿与事实确认', M03:'伏笔追踪', M04:'一致性检查'
}
const worlds = ['国家','宗门','地点','规则','技能','境界']
const layers = ['人际','势力','背景','技能克制']
const methods = { 人物:'SaveCharacter', 事件:'SaveEvent', 关系:'SaveRelation', 路线:'SaveRoute', 伏笔:'SaveClue', 事实:'SaveFact' }
const phases = ['埋设','推进','回收','放弃']
const sectionOptions = (sections: any[]) => sections.map((s,i) => <option key={s.id} value={s.id}>第 {i+1} 章 · {s.title}</option>)
const choices = (list: any[]) => list.map(e => <option key={e.id} value={e.id}>{e.name} · {e.kind} {e.alias}</option>)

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
  const [category,setCategory] = useState('')
  const [person,setPerson] = useState('')
  const [compare,setCompare] = useState(sections[0].id)
  const [until,setUntil] = useState(c)
  const [growth,setGrowth] = useState<any>()
  const [order,setOrder] = useState('story')
  const [zoom,setZoom] = useState(1)
  const [limit,setLimit]=useState(40)
  const [offset,setOffset] = useState(0)
  const [filter,updateFilter] = useState({center:'',layers:[] as string[],depth:1})
  const setFilter=(value:typeof filter)=>{setOffset(0);updateFilter(value)}
  const graph = page[0] === 'G'
  const memory = page[0] === 'M'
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
  useEffect(()=>{
    if(page!=='H03'||!data)return
    let live=true
    const id=person||data.full.nodes.find(e=>e.kind==='人物')?.id
    if(!id)return
    setGrowth(null)
    api.CompareCharacter(book,compare,until,observer,id).then(items=>live&&setGrowth(items)).catch(e=>live&&setGrowth({error:String(e)}))
    return ()=>{live=false}
  },[person,compare,until,data])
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
  const centers=useMemo(()=>graph?choices(nodes):null,[nodes,graph])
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
  const selected=person||people[0]?.id
  const links=(id:string)=>edges.filter(e=>e.left===id||e.right===id)
  const overdue=(e:any)=>e.status==='已确认'&&!e.stale&&e.due&&number(e.due)<number(c)&&['埋设','推进'].includes(e.phase||'埋设')
  const categoryOptions=page==='W01'?worlds:page==='M03'&&author?[...phases,'已逾期']:page==='M03'?phases:page==='H01'?['已确认','草案','归档']:[]
  const kinds=({W01:worlds,W03:['事件'],W04:['地点','路线'],W05:['技能','境界','规则'],H01:['人物'],H02:['人物'],H03:['人物'],M03:['伏笔']})[page]||[]
  let list=[...nodes,...edges].filter(e=>kinds.includes(e.kind)&&(category==='已逾期'?overdue(e):!category||[e.status,e.kind,e.phase].includes(category))&&
    [label(e),e.alias,e.detail,...links(e.id).map(label)].join(' ').includes(query))
  if(page==='W03') list.sort((a,b)=>order==='story'?a.order-b.order:number(a.read)-number(b.read))
  const card=(e:any)=><article className="card hover" key={e.id} style={{overflowWrap:'anywhere'}}>
    <div className="row sp"><h4>{label(e)}</h4><Badge tone={e.stale?'red':e.status==='已确认'?'green':'amber'}>{e.stale?'待重新绑定':e.status}</Badge></div>
    <div className="muted sm">{e.kind} {e.alias} · {position(e.from)} 起 {e.to&&'至 '+position(e.to)} {e.kind==='事件'&&' · 故事顺序 '+e.order} {e.read&&' · '+position(e.read)+' 披露'}</div>
    {e.kind==='伏笔'&&<p className="mt-sm">{e.phase||'埋设'} {author&&(e.due?' · '+position(e.due)+' 预期回收':' · 未定期限')} {overdue(e)&&<Badge tone="amber">已逾期</Badge>}</p>}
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
  const personPicker=<select className="select" aria-label="选择人物" style={{width:200}} value={selected||''} onChange={ev=>setPerson(ev.target.value)}>{choices(people)}</select>
  const moment=(m:any)=>m.id?<article className="card" style={{overflowWrap:'anywhere'}}>
    <h4>{m.name} {m.alias}</h4>
    <p className="muted sm">{position(m.from)} · {m.status}</p>
    <p style={{whiteSpace:'pre-wrap'}}>{m.detail}</p>
    {m.proof.block&&<button className="btn sm mt-sm" onClick={()=>setProof(m.proof)}>{m.proof.stale?'证据已失效 · 查看历史原文':'查看原文证据'}</button>}
    {m.proof.stale&&<button className="btn sm" onClick={()=>jump(m.proof.chapter,m.proof.block)}>定位来源</button>}
  </article>:<p className="muted">当前时点暂无可见记录</p>
  const view=data.limited?.nodes||[]
  const endpoints=new Set(edges.flatMap(e=>[e.left,e.right]))
  const graphEntries=graph?[...edges,...view.filter(n=>!endpoints.has(n.id))]:[]
  const bg=data.map&&[...data.map].reverse().find((x:any)=>x.kind==='地图')
  const search=<input className="input" style={{width:225}} placeholder="搜索名称、别名、势力或内容" aria-label="搜索" value={query} onChange={ev=>{setOffset(0);setQuery(ev.target.value)}}/>
  const mapUpload=async(file:File)=>{
    if(!file)return
    if(file.size>5*1024*1024||!['image/png','image/jpeg'].includes(file.type)){showToast('请选择不超过 5 MB 的 PNG 或 JPEG 图片');return}
    const reader=new FileReader()
    reader.onload=()=>open('地图',{id:bg?.id,name:file.name,detail:reader.result})
    reader.onerror=()=>showToast('图片读取失败')
    reader.readAsDataURL(file)
  }
  return <>
    {head}
    {page==='M01'&&<>
      <FactSearch evidence={evidence} position={position}/>
      <Summary key={data.tick} summary={data.summary} people={people} act={act} busy={busy||data.tick!==tick}/>
    </>}
    {page==='M02'&&(author?<Final chapter={data.current} busy={busy} act={act}/>:<Empty title="请切换到作者视角定稿"/>)}
    {page==='M04'&&<div className="grid">
      <div className="callout info">{author?'离线核对来源、势力归属、伏笔期限、技能习得、晴雨克制和同句行程。定稿时用“沈砚出生地=云城”记录事实，同名事实值变化时可对照两处原文。用“【北境】第十天”标注独立时间线，倒叙由你判断。':'受限视角不读取原文，请切换至作者视角核对。'}</div>
      {author&&data.issues.length===0&&<p className="muted">离线核对未发现上述问题。</p>}
      {data.issues.map((issue,i)=>{
        const refs=[issue.entry,...(issue.related||[])].map(id=>[...nodes,...edges].find(x=>x.id===id)).filter(Boolean)
        return <div key={i} className="card"><h4>{issue.reason}</h4>
          {issue.text&&<p className="mt-sm">本章原文 · <mark className="ev">{issue.text}</mark></p>}
          {issue.evidence?.map((ev,j)=><div className="mt-sm" key={j}>
            <button className="btn sm" onClick={()=>setProof(ev)}>{position(ev.chapter)} · {ev.stale?'历史原文':'原文证据'}</button> {ev.text}
          </div>)}
          <div className="tag-cloud mt">{issue.block&&<button className="btn sm" onClick={()=>jump(c,issue.block)}>核对本章</button>}
            {refs.map(e=><div key={e.id} className="tag-cloud">
              <button className="btn sm" onClick={()=>setEdit(e)}>查看设定 · {label(e)}</button>
            </div>)}
          </div></div>
      })}
      {author&&<MemoryReview key={tick} task="一致性检查"/>}
    </div>}
    {graph&&<>
      <div className="tag-cloud">{search}
        <select className="select" style={{width:155}} aria-label="中心节点" value={filter.center} onChange={ev=>setFilter({...filter,center:ev.target.value})}><option value="">全部节点</option>{centers}</select>
        {filter.center&&<button className="btn" onClick={()=>setFilter({...filter,depth:3-filter.depth})}>展开 {filter.depth} 层</button>}
        {layers.map(l=><label className="chip" key={l}><input type="checkbox" checked={filter.layers.includes(l)} onChange={ev=>setFilter({...filter,layers:ev.target.checked?[...filter.layers,l]:filter.layers.filter(x=>x!==l)})}/>{l}</label>)}
      </div>
      <p className="sm muted mt-sm">未勾选时显示全部图层 · 按名称选择中心人物或地点</p>
      <div className="tag-cloud mt-sm">
        <span role="status">共 {data.limited.total} 项关系及独立节点</span>
        <select className="select" aria-label="图谱每页条数" style={{width:130}} value={limit} onChange={ev=>{setOffset(0);setLimit(Number(ev.target.value))}}>
          <option value={40}>每页 40 项</option><option value={100}>每页 100 项</option>
        </select>
        <button className="btn sm" disabled={!offset} onClick={()=>setOffset(offset-limit)}>上一页</button>
        <span>{offset/limit+1} / {Math.max(1,Math.ceil(data.limited.total/limit))}</span>
        <button className="btn sm" disabled={offset+limit>=data.limited.total} onClick={()=>setOffset(offset+limit)}>下一页</button>
        <button className="btn sm" onClick={()=>{setQuery('');setFilter({center:'',depth:1,layers:[]})}}>清除筛选</button>
      </div>
      {!nodes.length?<Empty title="暂无可见节点" desc="请先建立人物、地点或势力。" action={author&&<button className="btn" onClick={()=>go('H01')}>人物名册</button>}/>:
        !view.length?<Empty title="没有匹配的记录"/>:
        page==='G01'?<Canvas nodes={view} edges={edges} select={setEdit} zoom={zoom} setZoom={setZoom}/>:
        <div className="grid ga mt">{graphEntries.map(card)}</div>}
    </>}
    {page==='W04'&&<>
      <div className="map" style={bg?{backgroundImage:'url('+bg.detail+')',backgroundSize:'100% 100%'}:{}} onClick={ev=>{
        if(!author)return
        const rect=ev.currentTarget.getBoundingClientRect()
        open('地点',{x:Math.round((ev.clientX-rect.left)*100/rect.width),y:Math.round((ev.clientY-rect.top)*100/rect.height)})
      }}>
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" width="100%" height="100%">
          {edges.filter(e=>e.kind==='路线').map(r=>{
            const l=nodes.find(e=>e.id===r.left),t=nodes.find(e=>e.id===r.right)
            return l&&t&&<line key={r.id} x1={l.x} x2={t.x} y1={l.y} y2={t.y} stroke="var(--accent)" strokeWidth=".5" strokeDasharray="1 1"/>
          })}
        </svg>
        {nodes.filter(e=>e.kind==='地点').map(e=><button key={e.id} className="pin" style={{left:e.x+'%',top:e.y+'%'}} onClick={ev=>{ev.stopPropagation();setEdit(e)}}>{e.name}</button>)}
        <div className="legend">相对坐标 · 不根据像素推算时间 {author&&'· 单击空白处落点'}</div>
      </div>
      {author&&<label className="label">导入已授权底图 <input type="file" accept="image/png,image/jpeg" onChange={ev=>mapUpload(ev.target.files?.[0])}/></label>}
    </>}
    {!graph&&(!memory||page==='M03')&&<>
      <div className="tag-cloud mt">
        {page!=='H03'&&page!=='H02'?search:personPicker}
        {categoryOptions.length>0&&<select className="select" aria-label="筛选" style={{width:120}} value={category} onChange={ev=>setCategory(ev.target.value)}><option value="">全部</option>{categoryOptions.map(k=><option key={k}>{k}</option>)}</select>}
        {page==='W03'&&<Tabs items={[['story','故事顺序'],['read','披露章节']]} value={order} onChange={setOrder}/>}
        {page==='W05'&&author&&<button className="btn" onClick={()=>open('关系',{name:'克制',layer:'技能克制'})}>新建克制规则</button>}
        {page==='W05'&&<button className="btn" onClick={()=>go('G01')}>查看克制关系</button>}
      </div>
      {page==='W05'&&<Power key={tick} rules={edges.filter(r=>r.kind==='关系'&&r.name!=='习得'&&(r.name==='克制'||r.layer==='技能克制'))} label={label} edit={setEdit}/>}
      {page==='H03'&&people.length>0?<div className="grid mt">
        <div className="grid g2">
          <label>起始章<select className="select" value={compare} onChange={ev=>setCompare(ev.target.value)}>{sections.slice(0,number(until)).map(s=><option key={s.id} value={s.id}>{position(s.id)} · {author&&s.title}</option>)}</select></label>
          <label>对比章<select className="select" value={until} onChange={ev=>setUntil(ev.target.value)}>{sections.slice(number(compare)-1,number(c)).map(s=><option key={s.id} value={s.id}>{position(s.id)} · {author&&s.title}</option>)}</select></label>
        </div>
        {!growth?<p role="status">读取经历中…</p>:growth.error?<p role="alert">{growth.error}</p>:<>
          {!growth.changes.length&&<p className="muted">两个时点的档案与关系没有差异。</p>}
          {growth.changes.map(({before,after,reason})=><section key={before.id||after.id}>
            <h4>{reason}</h4>
            <div className="grid g2">{moment(before)}{moment(after)}</div>
          </section>)}
          <h3>期间关系与技能 · {growth.relations.length} 条</h3>
          {growth.relations.map(e=><div key={e.id+e.from}>{moment(e)}</div>)}
          <h3>期间经历 · {growth.events.length} 件</h3>
          {growth.events.map(e=><div key={e.id+e.from}>{moment(e)}</div>)}
        </>}
      </div>:!list.length?<Empty title="没有匹配的记录" desc={author?'可新建记录，或调整搜索范围。':'请检查视角或章节。'}/>:<div className="grid ga mt">{list.filter(e=>page!=='H02'||e.id===selected).map(card)}</div>}
    </>}
    {edit&&<EntryForm entry={edit} nodes={nodes} current={data.current} busy={busy} close={()=>setEdit(null)} evidence={evidence} act={act}
      focus={graph?(center:string)=>{setQuery('');setFilter({...filter,center});setEdit(null)}:null}/>}
    {undo&&<Confirm title="撤销人物合并" body={<>将撤销从{position(undo.chapter)}开始的合并。「{undo.name}」从「{undo.into.name}」中分离，恢复原有关联。合并期间各章修改的别名和描述将一并撤销，姓名等其他改动保留。请在两分钟内确认。</>} confirmText="确认撤销" onClose={()=>setUndo(null)}
      onConfirm={()=>act(()=>api.UndoMerge(book,undo.into.id,undo.token),'合并已撤销')}/>}
    {merge&&<Modal title="合并人物" onClose={()=>setMerge(null)} footer={<>
      <button className="btn" data-autofocus onClick={()=>setMerge(null)}>取消</button>
      <button className="btn primary" disabled={!merge.token||busy} onClick={()=>act(()=>api.MergeCharacters(book,c,merge.from.id,merge.into.id,merge.alias,merge.detail,merge.token),'已合并，可从目标人物撤销')}>确认合并</button></>}>
      <h4>保留 {merge.into.name}，从本章起转移关联</h4>
      <p>合并期间修改的别名和描述按章保存。撤销合并时将恢复各自原有的别名和描述。</p>
      <label className="label">合并来源<select className="select" value={merge.from?.id||''} onChange={async ev=>{
        try{
          const m=await api.PreviewMerge(book,c,ev.target.value,merge.into.id)
          setMerge({...m,alias:[m.into.alias,m.from.name,m.from.alias].filter(Boolean).join('、'),detail:m.into.detail})
        }catch(e){showToast(String(e))}
      }}><option value="" disabled>请选择</option>{choices(people.filter(e=>e.id!==merge.into.id))}</select></label>
      {merge.from&&<><p>来源档案 · {merge.from.detail} · 涉及 {merge.links} 处关联。请在两分钟内确认。</p>
        <label className="label">合并后别名<input className="input" value={merge.alias} onChange={ev=>setMerge({...merge,alias:ev.target.value})}/></label>
        <label className="label">保留档案<textarea className="textarea" value={merge.detail} onChange={ev=>setMerge({...merge,detail:ev.target.value})}/></label>
      </>}
    </Modal>}
    {proof&&<Modal title="原文证据" onClose={()=>setProof(null)} footer={<button className="btn" onClick={()=>jump(proof.chapter,proof.block)}>打开来源章节</button>}>
      <p>{position(proof.chapter)} · 修订 {proof.revision.slice(0,8)}</p>
      {proof.stale&&<div className="callout warn">该段已变更，以下为历史原文。请重新绑定。</div>}
      <p className="mt"><mark className="ev">{proof.text}</mark></p>
    </Modal>}
  </>
}

function Power({rules,label,edit}:any){
  const {book,chapter,observer}=useApp()
  const [id,setId]=useState(rules[0]?.id)
  const [scene,setScene]=useState('')
  const [result,setResult]=useState('')
  const [busy,setBusy]=useState(false)
  const rule=rules.find(r=>r.id===id)
  if(!rule)return <p className="muted mt">暂无可用克制规则</p>
  async function check(){
    setBusy(true)
    try{
      const r=await api.CheckPower(book,chapter.id,observer,id,scene)
      setResult(r.state+' · '+r.reason)
    }catch(e){setResult(String(e))}
    finally{setBusy(false)}
  }
  return <section className="card mt">
    <div className="tag-cloud">
      <select className="select" style={{width:280}} aria-label="克制规则" disabled={busy} value={id} onChange={ev=>{setId(ev.target.value);setResult('')}}>
        {rules.map(r=><option key={r.id} value={r.id}>{label(r)}</option>)}
      </select>
      <button className="btn" onClick={()=>edit(rule)}>查看规则</button>
    </div>
    <p className="sm muted mt-sm">条件 · {rule.detail||'待补充'}　例外 · {rule.except||'未设置'}</p>
    <label className="label">场景描述<input className="input" placeholder="例如，大雨倾盆，夜间结界已开启" disabled={busy} value={scene} onChange={ev=>{setScene(ev.target.value);setResult('')}}/></label>
    <div className="tag-cloud mt-sm"><button className="btn" disabled={busy} onClick={check}>核对克制条件</button><span role="status">{result}</span></div>
  </section>
}

function EntryForm({entry,nodes,current,close,busy,evidence,act,focus}:any) {
  const {book,chapter,sections,observer,showToast}=useApp()
  const closedClue=entry.kind==='伏笔'&&['回收','放弃'].includes(entry.phase)
  const [e,set]=useState(()=>entry.kind==='伏笔'&&!closedClue&&entry.id&&entry.from!==chapter.id&&observer==='作者'
    ? {...entry,from:chapter.id,phase:'推进',block:'',revision:''} : entry)
  const author=observer==='作者'
  const people=nodes.filter(n=>n.kind==='人物'&&n.id!==e.id)
  const patch=(k:string,v:any)=>set({...e,[k]:v})
  const select=(k:string,label:string,children:any)=><label className="label">{label}<select className="select" value={e[k]||''} onChange={ev=>patch(k,ev.target.value)}>{children}</select></label>
  const options=(values:string[])=>values.map(v=><option key={v}>{v}</option>)
  const field=(k:string,label:string,numeric=false)=><label className="label">{label}<input className="input" value={e[k]??''} type={numeric?'number':'text'} onChange={ev=>patch(k,numeric?Number(ev.target.value):ev.target.value)}/></label>
  const method=methods[e.kind]||'SaveWorldEntry'
  const edge=e.kind==='关系'||e.kind==='路线'
  const power=e.kind==='关系'&&e.name!=='习得'&&(e.name==='克制'||e.layer==='技能克制')
  const [preview,setPreview]=useState<any>()
  const [checking,setChecking]=useState(false)
  const hits=preview?.entry===e?preview.hits:null
  const analyze=async()=>{
    setChecking(true)
    try{setPreview({entry:e,hits:await api.PreviewWorldChange(book,e)})}
    catch(error){showToast(String(error))}
    finally{setChecking(false)}
  }
  const endpoints=choices(nodes.filter(n=>e.kind!=='路线'||n.kind==='地点'))
  const name=(id:string)=>nodes.find(n=>n.id===id)?.name
  const chapters=sectionOptions(sections)
  const save=()=>act(async()=>{
    if(e.kind==='地图') await api.SaveMap(book,e)
    else await api[method](book,e)
  })
  return <Drawer title={(author?(e.id?'编辑':'新建'):'查看')+e.kind} onClose={close} width={465}
    footer={<><button className="btn" onClick={close}>关闭</button>
      {author&&(edge||worlds.includes(e.kind))&&<button className="btn" disabled={busy||checking} onClick={analyze}>预览章节影响</button>}
      {author&&<button className="btn primary" disabled={busy||checking||!e.name?.trim()||edge&&(!e.left||!e.right)} onClick={save}>确认保存</button>}</>}>
    {hits&&<section role="status" ref={el=>el?.scrollIntoView({block:'nearest'})} className="callout info" style={{maxHeight:210,overflow:'auto'}}>
      <h4>可能影响 {hits.length} 章</h4>
      {hits.map(h=><p className="sm" key={h.chapter}>
        第 {sections.findIndex(s=>s.id===h.chapter)+1} 章 · {h.reason}
      </p>)}
    </section>}
    {focus&&e.id&&<div className="tag-cloud">{(edge?[e.left,e.right]:[e.id]).map(id=><button key={id} className="btn sm" onClick={()=>focus(id)}>展开邻居 · {name(id)}</button>)}</div>}
    <fieldset disabled={!author} style={{border:0,padding:0,minWidth:0}}>
      {!e.id&&worlds.includes(e.kind)&&select('kind','类型',options(worlds))}
      {field('name',e.kind==='关系'?'关系类型（如归属、隶属、习得、克制）':e.kind==='路线'?'交通方式':'名称')}
      {nodes.some(n=>n.id!==e.id&&n.name===e.name)&&<p className="err-t">已有同名条目，请通过别名或描述区分。</p>}
      {e.kind==='人物'&&field('alias','别名')}
      {edge&&<>
        <div className="grid g2">
          {select('left','起点',<><option value="">请选择</option>{endpoints}</>)}
          {select('right','终点',<><option value="">请选择</option>{endpoints}</>)}
        </div>
        {e.kind==='关系'?select('layer','图层',options(layers)):field('minutes','单程耗时（分钟，0 表示未知）',true)}
        <label className="label"><input type="checkbox" checked={!!e.both} onChange={ev=>patch('both',ev.target.checked)}/> 双向 · {name(e.left)} {e.both?'↔':'→'} {name(e.right)}</label>
        {field('except',power?'克制例外（用顿号分隔，任一命中即例外）':'例外条件（段落包含此词时不提示）')}
      </>}
      {e.kind==='地点'&&<div className="grid g2">{field('x','横向百分比',true)}{field('y','纵向百分比',true)}</div>}
      {e.kind==='事件'&&field('order','故事时间顺序',true)}
      {e.kind==='伏笔'&&<div className="grid g2">{select('phase','进度',options(e.id?phases:['埋设']))}{select('due','预期回收',<><option value="">未设期限</option>{chapters}</>)}</div>}
      {['事件','伏笔'].includes(e.kind)&&<div className="tag-cloud mt">{people.map(n=><label key={n.id} className="chip"><input type="checkbox" checked={e.people?.includes(n.id)||false} onChange={ev=>patch('people',ev.target.checked?[...(e.people||[]),n.id]:e.people.filter(id=>id!==n.id))}/>{n.name}</label>)}</div>}
      {author&&e.people?.some(id=>!name(id))&&<p className="callout info sm">已保留历史参与人。若要在本章推进伏笔，可<button className="btn sm" onClick={()=>patch('people',e.people.filter(id=>name(id)))}>移除本章不可见的参与人</button></p>}
      {e.kind==='地图'?<img alt="底图校准预览" style={{width:'100%'}} src={e.detail}/>:<label className="label">{e.kind==='人物'?'身份、目标、外貌、性格与语气':e.kind==='技能'?'境界、条件、环境与代价':e.kind==='事件'?'时间、地点与经过':power?'克制条件（须全部满足，如 雨中、夜间）':edge?'条件与依据':'详细设定'}
        <textarea className="textarea" rows={4} value={e.detail||''} onChange={ev=>patch('detail',ev.target.value)}/></label>}
      {author&&e.kind==='人物'&&<p className="sm muted">在档案另起一行写“变化原因：”及缘由，成长对比会单独显示。可绑定触发事件所在段落。</p>}
      {select('status','状态',options(['已确认','草案','废止',...(e.kind==='人物'?['归档']:[])]))}
      <div className="grid g2">
        {select('from','自此章起生效',e.mergeStart?chapters.slice(sections.findIndex(s=>s.id===e.mergeStart)):chapters)}
        {e.mergeStart&&<p className="muted sm">编辑合并前的独立档案，请先切换到对应章节。</p>}
        {author&&select('to','结束章（含）',<><option value="">持续生效</option>{chapters}</>)}
      </div>
      {author&&<>
        {entry.id&&entry.from!==chapter.id&&(closedClue?<p className="callout info sm">伏笔已{entry.phase}，保存将修改原记录。如需继续推进，请先更正结束时的进度。</p>:<button type="button" className="btn sm mt-sm" onClick={()=>patch('from',chapter.id)}>从当前章生效，保留早期版本</button>)}
        <p className="muted sm mt-sm">{e.name==='习得'?'更正习得日期将同步更新早期章节的技能记录。':'修改将影响自生效章至结束章或下一版本前的记录。'}</p>
        {select('read','读者披露章',<><option value="">不向读者披露</option>{chapters}</>)}
        {people.length>0&&<details className="mt"><summary>人物得知章节 · 默认未知</summary>
          {people.map(n=><label className="label" key={n.id}>{n.name}<select className="select" value={e.known?.[n.id]||''} onChange={ev=>{
            const map={...e.known}
            if(ev.target.value)map[n.id]=ev.target.value
            else delete map[n.id]
            patch('known',map)
          }}><option value="">未知</option>{chapters}</select></label>)}
        </details>}
        {e.kind!=='地图'&&<>
          {entry.block&&<button className="btn sm mt-sm" onClick={()=>evidence(entry)}>查看原文</button>}
          <label className="label">绑定当前章证据<select className="select" value={e.revision?'original':e.block||''} onChange={ev=>set(ev.target.value==='original'?{...e,block:entry.block,revision:entry.revision}:{...e,block:ev.target.value,revision:'',from:ev.target.value?chapter.id:e.from})}>
            <option value="">不绑定</option>
            {entry.block&&<option value="original">原有证据{entry.stale?' · 已失效，请重选':''}</option>}
            {current.blocks.map((b,i)=>b.text.trim()&&<option key={b.id} value={b.id}>{i+1} · {b.text.slice(0,42)}</option>)}
          </select></label>
        </>}
      </>}
    </fieldset>
  </Drawer>
}

function Final({chapter,busy,act}:any) {
  const {book,go,reload}=useApp()
  const [op]=useState(()=>crypto.randomUUID())
  const [facts,setFacts]=useState<any[]>(()=>chapter.blocks.filter(b=>b.text.trim()).map(b=>({block:b.id,name:b.text.split(/[。！？]/)[0].slice(0,100),source:b.text})))
  const patch=(i:number,k:string,v:any)=>setFacts(list=>list.map((f,j)=>i===j?{...f,[k]:v}:f))
  const picked=facts.filter(f=>f.on)
  const commit=()=>act(async()=>{
    await api.FinalizeChapter(book,{operation:op,chapter:chapter.id,version:chapter.version,facts:picked.map(f=>({block:f.block,name:f.name,read:f.read?chapter.id:''}))})
    await reload()
    go('M01')
  },'正文已定稿，已写入 '+picked.length+' 条事实')
  return <div className="grid">
    <div className="callout info">草稿版本 {chapter.version} · 以下候选摘自段首，可修改或跳过。仅勾选的事实生效，默认仅作者可见。重新定稿后，旧事实将标记为待核对。</div>
    {facts.map((f,i)=><article className="card" key={f.block}>
      <p style={{whiteSpace:'pre-wrap'}}>{f.source}</p>
      <label className="label"><input type="checkbox" checked={!!f.on} onChange={ev=>patch(i,'on',ev.target.checked)}/> 确认事实</label>
      <input className="input" aria-label={'第 '+(i+1)+' 条事实'} value={f.name} onChange={ev=>patch(i,'name',ev.target.value)}/>
      {f.on&&<label className="label"><input type="checkbox" checked={!!f.read} onChange={ev=>patch(i,'read',ev.target.checked)}/> 本章向读者披露此事实</label>}
    </article>)}
    <div className="row gap"><button className="btn" onClick={()=>go('C03')}>返回写作台</button>
      <button className="btn primary" disabled={busy||!facts.length||picked.some(f=>!f.name.trim())} onClick={commit}>确认定稿 · {picked.length} 条事实</button></div>
  </div>
}

function MemoryReview({task,copy,disabled}: {task:string,copy?:(r:any)=>void,disabled?:boolean}) {
  const {book,chapter,observer,draft,setDraft,go,jump}=useApp()
  const [list,setList]=useState<any[]>([])
  const [selected,setSelected]=useState(draft.reviewTask===task?draft.review:'')
  const [error,setError]=useState('')
  const summary=task==='前情摘要'
  useEffect(()=>{
    let live=true
    api.StoryCandidates(book,chapter.id,observer,task)
      .then(rows=>{if(live)setList(rows||[])})
      .catch(err=>{if(live)setError(String(err))})
    return ()=>{live=false}
  },[book,chapter.id,chapter.version,task,observer])
  const candidate=selected?list.find(r=>r.id===selected):list[0]
  const prepare=()=>{
    const text=summary
      ? '用约 300 字提炼本章转折、人物目标变化、已揭示的事实和未解伏笔。只依据本章正文，先前摘要仅作背景。每处关键转折附原文短引，格式为第3段「原文连续短句」。'
      : '逐项检查人物动机与已知信息、天气和技能条件、行程的各段交通方式与耗时。每项先给出第3段「原文连续短句」这样的准确引文，再给设定依据、矛盾或疑问及最小修改建议。信息不足请标记为待核实。'
    setDraft({task,text,model:'',thread:'',threadScope:JSON.stringify([book,chapter.id,observer])})
    go('A01')
  }
  return <section className="card mt">
    <div className="row sp">
      <h4>{summary?'语义摘要候选':'模型复核 · 动机、天气与行程'}</h4>
      <button className="btn" onClick={prepare} disabled={disabled}>预览{task}请求</button>
    </div>
    <p className="sm muted">对话页将展示接收方、本章全文、可见设定和先前摘要，确认后才发送。只显示当前版本已完成的结果。</p>
    {error&&<p role="alert" className="err-t">{error}</p>}
    {list.length>0&&<label className="label">候选记录
      <select className="select" value={candidate?.id||''} onChange={e=>setSelected(e.target.value)}>
        {!candidate&&<option value="" disabled>原候选已失效，请重新选择</option>}
        {list.map(r=><option key={r.id} value={r.id}>{r.stamp} · {r.destination}</option>)}
      </select>
    </label>}
    {selected&&!candidate&&!error&&<p className="muted mt">所选回复不属于本章当前版本，或本章尚未定稿。</p>}
    {candidate&&<>
      <div className="mt"><Badge tone="amber">待作者核实</Badge></div>
      <p className="mt-sm" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{candidate.text}</p>
      <p className="sm muted mt">逐字匹配的原文 · {candidate.evidence?.length||0} 处。其余引文请手动核对。</p>
      <div className="tag-cloud mt-sm">{candidate.evidence?.map((e,i)=>
        <button className="btn sm" key={i} title={e.text} onClick={()=>jump(e.chapter,e.block)}>第 {chapter.blocks.findIndex(b=>b.id===e.block)+1} 段 · {e.text.slice(0,18)}</button>)}</div>
      {copy&&<button className="btn mt" disabled={disabled} onClick={()=>copy(candidate)}>填入编辑区，暂不保存</button>}
    </>}
  </section>
}

function FactSearch({evidence,position}){
  const {book,chapter,observer,showToast}=useApp()
  const [query,type]=useState('')
  const [hits,setHits]=useState<any[]>(null)
  useEffect(()=>{
    setHits(null)
    if(!query.trim())return
    let live=true
    const timer=setTimeout(()=>api.FindFacts(book,chapter.id,observer,query)
      .then(rows=>{if(live)setHits(rows)}).catch(e=>{if(live)showToast(e)}),240)
    return ()=>{live=false;clearTimeout(timer)}
  },[book,chapter.id,observer,query])
  return <section className="card" style={{marginBottom:14}}>
    <div className="row gap"><h4>查找已确认事实</h4>
      <input className="input grow" type="search" value={query} onChange={e=>type(e.target.value)} maxLength={120}
        placeholder="例如，陆遥何时离开宗门？" aria-label="查找已确认事实"/>
    </div>
    <p className="sm muted mt-sm">{hits?.length===0?'未找到已确认的相关事实。':'只查询当前章节和视角能看到的事实，最多显示五条。'}</p>
    {hits?.map(f=><div className="row gap mt-sm" key={f.id}>
      <Badge>{position(f.from)}</Badge><p className="grow">{f.name}</p>
      {observer==='作者'&&f.block&&<button className="btn sm" onClick={()=>evidence(f)}>原文证据</button>}
    </div>)}
  </section>
}

function Summary({summary,people,busy,act}:any){
  const {book,chapter,observer,sections,jump}=useApp()
  const [s,set]=useState(summary)
  const author=observer==='作者'
  const [target,setTarget]=useState(observer)
  const changed=s.text!==summary.text||s.locked!==summary.locked||!!s.runId
  return <>
    {author&&s.pending?.length>0&&<details className="callout warn" style={{marginBottom:14}}>
      <summary>有 {s.pending.length} 章作者摘要已停用 · 查看受影响章节</summary>
      <p className="sm mt-sm">选择章节重新定稿或重建。锁定稿需核对后确认保存，受限视角的摘要需另行确认。</p>
      <div className="tag-cloud mt-sm">{s.pending.map(job=><button key={job.chapter} className="btn sm"
        disabled={busy||changed||job.chapter===chapter.id} onClick={()=>jump(job.chapter)}>
        第 {sections.findIndex(x=>x.id===job.chapter)+1} 章 · {job.state}
      </button>)}</div>
    </details>}
    <article className="card">
    <div className="row sp"><h4>本章前情</h4><Badge tone={s.stale?'amber':'green'}>{s.stale?'内容过期 · 已停用':s.current?'已定稿':'尚未定稿'}</Badge></div>
    {s.revision&&<p className="muted sm">来源修订 {s.revision.slice(0,8)} · {s.updated} UTC</p>}
    {author?<>
      <textarea className="textarea mt" rows={8} aria-label="前情摘要" value={s.text} onChange={ev=>set({...s,text:ev.target.value})} placeholder="定稿后自动摘录本章，可在此手动修订。"/>
      {s.runId&&<p className="callout warn mt-sm">模型候选尚未保存。核实正文与引文后，再确认写入作者摘要。</p>}
      <div className="tag-cloud mt">
        <label><input type="checkbox" checked={s.locked} onChange={ev=>set({...s,locked:ev.target.checked})}/> 锁定摘要</label>
        <label>保存至 <select className="select" disabled={!!s.runId} style={{width:160}} value={target} onChange={ev=>setTarget(ev.target.value)}><option>作者</option><option>读者</option>{choices(people)}</select></label>
        <button className="btn" disabled={busy||changed||s.locked||!s.current} onClick={()=>act(()=>api.RebuildSummary(book,chapter.id),'已从正文重新摘录')}>离线重建</button>
        {changed&&<button className="btn" disabled={busy} onClick={()=>set(summary)}>还原编辑区</button>}
        <button className="btn primary" disabled={busy||!s.current||!s.text.trim()} onClick={()=>act(()=>api.SaveSummary(book,{...s,observer:target,revision:s.current}))}>确认保存</button>
      </div>
      {target!=='作者'&&<p className="callout warn mt">请先删除未披露的情节。保存后，此摘要将用于所选视角的模型请求。</p>}
    </>:<p className="mt" style={{whiteSpace:'pre-wrap'}}>{s.text||'当前视角暂无可用摘要'}</p>}
  </article>
    {author&&s.current&&<>
      {changed&&<p className="muted sm mt">请先保存或还原正在编辑的摘要，再生成或填入其他候选。</p>}
      <MemoryReview task="前情摘要" disabled={busy||changed} copy={!s.locked?r=>{setTarget('作者');set({...s,text:r.text,runId:r.id})}:undefined}/>
    </>}
  </>
}

function Canvas({nodes,edges,select,zoom,setZoom}:any){
  if(nodes.length>12||edges.length>16){
    const byId=new Map<string,any>(nodes.map(n=>[n.id,n]))
    const groups=new Map<string,any[]>()
    const linked=new Set<string>()
    const node=(n:any)=><button className="btn" key={n.id} onClick={()=>select(n)}>{n.name} · {n.kind}</button>
    for(const e of edges){
      linked.add(e.left);linked.add(e.right)
      const id=['归属','隶属'].includes(e.name)?e.right:e.left
      if(!groups.has(id))groups.set(id,[])
      groups.get(id)!.push(e)
    }
    return <div className="graph-box mt" style={{padding:16,maxHeight:600,overflow:'auto'}}>
      <p className="muted sm">按所属势力或起点分组 · 单击标题折叠关系</p>
      {[...groups].map(([id,links])=><details key={id} open className="mt">
        <summary>{byId.get(id)?.name} · {links.length} 条关系</summary>
        {links.map(e=><div className="tag-cloud mt-sm" key={e.id}>
          {node(byId.get(e.left))}
          <button className="chip" onClick={()=>select(e)}>{e.both?'←':'─'} {e.name} →</button>
          {node(byId.get(e.right))}
        </div>)}
      </details>)}
      <div className="tag-cloud mt">{nodes.filter(n=>!linked.has(n.id)).map(node)}</div>
    </div>
  }
  const size=Math.max(680, nodes.length*50)
  const points=new Map<string,number[]>()
  nodes.forEach((e,i)=>{
    const angle=i*2*Math.PI/nodes.length
    points.set(e.id,nodes.length===1?[size/2,size/2]:[size/2+size*.4*Math.cos(angle),size/2+size*.4*Math.sin(angle)])
  })
  return <div className="graph-box mt" style={{overflow:'auto',maxHeight:600}}>
    <div className="tag-cloud" style={{position:'sticky',top:8,left:8}}>
      <button className="btn sm" aria-label="缩小" onClick={()=>setZoom(Math.max(.5,zoom-.25))}>−</button>
      <button className="btn sm" aria-label="放大" onClick={()=>setZoom(Math.min(3,zoom+.25))}>＋</button>
      <span className="chip">{nodes.length} 个节点</span>
    </div>
    <svg viewBox={'0 0 '+size+' '+size} style={{height:size*zoom*.83,minWidth:size*zoom*.83}}>
      <defs><marker id="end" orient="auto-start-reverse" markerWidth="8" markerHeight="8" refX="7" refY="3"><path d="M0,0 L7,3 L0,6" fill="var(--muted)"/></marker></defs>
      {edges.map(e=>{
        const a=points.get(e.left),b=points.get(e.right)
        if(!a||!b)return null
        const theta=Math.atan2(b[1]-a[1],b[0]-a[0])
        const dx=44*Math.cos(theta),dy=44*Math.sin(theta)
        return <g key={e.id} className="gnode" tabIndex={0} role="button" aria-label={e.name} onClick={()=>select(e)} onKeyDown={ev=>ev.key==='Enter'&&select(e)}>
          <line x1={a[0]+dx} y1={a[1]+dy} x2={b[0]-dx} y2={b[1]-dy} stroke="var(--muted)" strokeWidth={2} markerEnd="url(#end)" markerStart={e.both?'url(#end)':undefined}/>
          <text x={(a[0]+b[0])/2} y={(a[1]+b[1])/2-6} textAnchor="middle" fill="var(--ink)">{e.name}</text>
        </g>
      })}
      {nodes.map(e=>{
        const [x,y]=points.get(e.id)
        return <g key={e.id} className="gnode" tabIndex={0} role="button" aria-label={e.name} onClick={()=>select(e)} onKeyDown={ev=>ev.key==='Enter'&&select(e)}>
          <circle cx={x} cy={y} r={42} fill="var(--card)" stroke={e.kind==='人物'?'var(--accent)':'var(--jade)'} strokeWidth={2}/>
          <text x={x} y={y} textAnchor="middle" fontWeight="bold">{e.name.slice(0,5)}</text>
          <text x={x} y={y+19} textAnchor="middle" fill="var(--muted)" fontSize={12}>{e.kind}</text>
        </g>
      })}
    </svg>
  </div>
}
