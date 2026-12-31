import { useEffect, useRef, useState } from 'react'
import { FileUp, Search, Star, WifiOff } from 'lucide-react'
import { useApp } from '../../store'
import { Badge, Confirm, Drawer, Empty, Modal, PageHead } from '../../ui'
import { api } from '../../desktop'
import { selection, kinds, blank, grant, type Source, type Entry } from './selection'

const origins=['中文维基文库','Open Library','Apple Books']
const entryKey=(e:Entry)=>JSON.stringify([e.origin,e.title.trim(),e.author,e.edition])
const sourceState=(e:Entry)=>e.availableCount?'可分析':e.sourceCount?'待授权':'未关联文本'

export function Catalog() {
  const { book, go, prefs, showToast } = useApp()
  const [q, query] = useState('')
  const [list, setList] = useState<Entry[]>([])
  const [detail, setDetail] = useState<Entry>()
  const [progressOnly,setProgressOnly]=useState(false)
  const [draft, setDraft] = useState<typeof blank>()
  const [edit, setEdit] = useState<Source | null>()
  const [revoke, setRevoke] = useState<Source & {token:string}>()
  const [training, setTraining] = useState<{source:Source,count:number,sample:string}>()
  const [warning, warn] = useState('')
  const [failed, setFailed] = useState<string[]>([])
  const [site,setSite]=useState('')
  const [busy, setBusy] = useState(false)
  const [stars, setStars] = useState(false)
  const [status,setStatus]=useState('')
  const [saving,setSaving]=useState(false)
  const [selected,select]=useState<string[]>([])
  const request = useRef(0)
  const active=useRef('')
  const [pending,setPending]=useState<string[]>([])
  const stop=()=>{
    ++request.current
    if(active.current) api.CancelCatalog(active.current).catch((e:any)=>showToast(String(e)))
    active.current=''
  }
  const search = async (text: string, online = false, retry = false) => {
    stop()
    const n = request.current
    setBusy(true)
    setPending([])
    setFailed([])
    warn('')
    try {
      if(!online){
        const res=await api.SearchCatalog(book,text,false)
        if(n===request.current)setList(res.entries)
        return
      }
      const sources=retry?failed:site?[site]:origins
      setPending(sources)
      const id=await api.BeginCatalog(book,text)
      if(n!==request.current){await api.CancelCatalog(id);return}
      active.current=id
      await Promise.all(sources.map(async origin=>{
        try{
          const res=await api.CatalogSource(id,origin)
          if(n!==request.current)return
          setList(rows=>[...rows.filter(e=>e.id||e.origin!==origin),...res.entries])
          if(res.warning)throw Error(res.warning)
        }catch(e){
          if(n!==request.current)return
          setFailed(previous=>[...previous,origin])
          warn(previous=>[previous,e instanceof Error?e.message:String(e)].filter(Boolean).join('；'))
        }finally{
          if(n===request.current)setPending(left=>left.filter(s=>s!==origin))
        }
      }))
    } catch (e) { if (n === request.current) showToast(String(e)) }
    finally { if (n === request.current) {stop();setPending([]);setBusy(false)} }
  }
  useEffect(() => {
    const n = ++request.current
    select([])
    setFailed([])
    setPending([])
    warn('')
    setList([])
    setBusy(true)
    const timer = setTimeout(() => { if (n === request.current) search(q) }, 180)
    return () => { stop(); clearTimeout(timer) }
  }, [book, q, prefs.offline])
  const open = async (id: string, progress=false) => {
    try {
      const item:Entry=await api.GetCatalogEntry(book,id)
      setProgressOnly(progress)
      setDetail(item)
      setList(rows=>rows.map(e=>e.id===id?{...e,sourceCount:item.sourceCount,availableCount:item.availableCount,reviewCount:item.reviewCount}:e))
    } catch (e) { showToast(String(e)) }
  }
  const analyze=(entry:string,source='',token='',filter='')=>{
    const current=selection.review
    if(current?.dirty.size && (token || entry!==current.entry || (source && source!==current.source)) &&
      !window.confirm('当前「'+current.kind+'」还有 '+current.dirty.size+' 章修改未保存。切换将丢失这些修改，确定继续吗？')) return
    Object.assign(selection,{book,entry,source,resume:token?{token,filter}:undefined})
    go('L04')
  }
  const create = async () => {
    setSaving(true)
    try {
      const id = await api.SaveBookmark(book, draft)
      setDraft(undefined)
      query(''); setStars(false); setStatus(''); await open(id)
      await search('')
    } catch (e) { showToast(String(e)) }
    finally {setSaving(false)}
  }
  const saved=new Set(list.filter(e=>e.id).map(entryKey))
  const visible = list.filter(e => {
    if(e.id)return (!stars||e.star)&&(status==='有核对进度'?e.reviewCount>0:!status||sourceState(e)===status)
    if(status||stars||saved.has(entryKey(e)))return false
    saved.add(entryKey(e))
    return true
  })
  const available=visible.filter(e=>!e.id)
  const chosen=available.filter(e=>selected.includes(entryKey(e)))
  const bookmark=async(items:Entry[])=>{
    setSaving(true)
    try{
      const first=items[0]
      const ids:string[]=first.id?[await api.SaveBookmark(book,{id:first.id,star:!first.star})]:await api.SaveBookmarks(book,items)
      setList(rows=>rows.map(e=>{
        const i=items.indexOf(e)
        return i<0?e:{...e,id:ids[i],star:!e.star,cachedAt:undefined}
      }))
      if(!first.id){
        select(keys=>keys.filter(k=>!items.some(e=>entryKey(e)===k)))
        showToast('已收藏 '+items.length+' 本书')
      }
    }catch(e){showToast(String(e))}
    finally{setSaving(false)}
  }
  const prepareTraining = async (source:Source) => {
    try {
      const info = await api.PreviewTraining(book,source.id,source.revision)
      setTraining({source,...info})
    } catch (e) { showToast(String(e)) }
  }
  const exportTraining = async () => {
    setBusy(true)
    try {
      if (await api.ExportTraining(book,training.source.id,training.source.revision)) {
        setTraining(undefined)
        showToast('已将训练数据保存到本地')
      }
    } catch (e) { showToast(String(e)) }
    finally { setBusy(false) }
  }
  const close = () => setDetail(undefined)
  return <>
    <PageHead title="小说搜索" desc="本地书单支持简繁体混合检索。仅在联网查询、重试或站外搜索时发送检索词。"
      actions={<><button className="btn" onClick={() => go('L05')}>我的素材卡</button><button className="btn primary" onClick={() => setDraft({...blank, title:q})}>新建书目</button></>} />
    <div className="card col gap">
      <div className="row gap wrap">
        <Search size={16} />
        <input type="search" className="input grow" aria-label="本地检索词" placeholder="本地按书名、作者、版本、来源检索，用空格组合" value={q} onChange={e => query(e.target.value)} />
        <label className="check"><input type="checkbox" checked={stars} onChange={e => {setStars(e.target.checked);select([])}} />仅收藏</label>
        <select className="select" aria-label="资料状态" style={{width:'auto'}} value={status} onChange={e=>{setStatus(e.target.value);select([])}}>
          <option value="">全部资料状态</option>
          {['可分析','有核对进度','待授权','未关联文本'].map(label=><option key={label}>{label}</option>)}
        </select>
        <select className="select" aria-label="联网来源" style={{width:'auto'}} disabled={busy||prefs.offline} value={site}
          onChange={e=>{setSite(e.target.value);setFailed([]);warn('')}}>
          <option value="">全部三个来源</option>
          {origins.map(name=><option key={name}>{name}</option>)}
        </select>
        <button className="btn" disabled={busy || prefs.offline || !q.trim()} onClick={() => {setStars(false);setStatus(''); search(q, true)}}>联网查询</button>
      </div>
      {prefs.offline ? <div className="row gap sm muted"><WifiOff size={14} />纯离线模式，仅查询本地书单和本次运行的缓存</div> :
        <div className="row gap wrap sm muted">站外入口
          {['起点','番茄','晋江','Open Library'].map(site => <button key={site} className="btn sm" onClick={() => api.OpenCatalogSite(site,q).catch((e:any) => showToast(String(e)))}>{site}{site === '晋江' ? '首页' : '搜索'} ↗</button>)}
        </div>}
      {warning && <div className="callout warn sm row gap wrap"><span role="status" className="grow">{warning}</span>
        {!prefs.offline && failed.length > 0 && <button className="btn sm" disabled={busy} onClick={() => search(q, true, true)}>只重试失败来源</button>}
      </div>}
      {visible.some(e=>e.cachedAt)&&<p className="sm muted">缓存来自本次运行中相同作品和检索词的查询，退出后清除。需要长期保留的书目可收藏到本地。</p>}
      {available.length>0&&<div className="row gap wrap">
        <button className="btn sm" disabled={saving} onClick={()=>select(chosen.length===available.length?[]:available.map(entryKey))}>{chosen.length===available.length?'取消全选':'全选可收藏书目'}</button>
        <button className="btn sm primary" disabled={saving||!chosen.length} onClick={()=>bookmark(chosen)}>收藏所选（{chosen.length}）</button>
      </div>}
    </div>
    {pending.length>0 ? <div className="row gap wrap mt">
      <span role="status" className="sm muted grow">正在查询 {pending.join('、')}…</span>
      <button className="btn sm" onClick={()=>{
        stop()
        setBusy(false)
        setPending([])
        setFailed(previous=>[...previous,...pending])
        warn(previous=>[previous,pending.join('、')+' 已停止查询'].filter(Boolean).join('；'))
      }}>停止查询</button>
    </div> : busy&&<p role="status" className="mt muted">正在查询书目…</p>}
    {!visible.length ? !busy &&
      <Empty title={status?'没有符合筛选条件的本地书目':failed.length&&!stars?'联网查询未完成':q || stars ? '没有匹配的书目' : '本地书单还是空的'}
        desc={status?'可切换资料状态，或在详情中关联文本和更新许可。':failed.length&&!stars?'部分来源未能返回结果。可重试失败来源，或选择其他来源查询。':'新建书目后，可关联你有权使用的 TXT 或 Markdown 文本。'} /> :
      <table className="t mt"><thead><tr><th>书名</th><th>作者</th><th>版本</th><th>来源</th><th>操作</th></tr></thead>
        <tbody>{visible.map(e => <tr key={e.id || entryKey(e)}>
          <td>{e.id ? <button className="btn ghost" onClick={() => open(e.id)}>{e.title}</button> : <label className="check">
            <input type="checkbox" aria-label={['选择',e.title,e.author,e.edition,e.origin].join(' ')} disabled={saving} checked={selected.includes(entryKey(e))}
              onChange={ev=>select(ev.target.checked?[...selected,entryKey(e)]:selected.filter(k=>k!==entryKey(e)))}/>{e.title}
          </label>}
          {e.id&&<div className="sm muted">{e.availableCount?e.availableCount+' 份可分析 · 共 '+e.sourceCount+' 份':sourceState(e)}</div>}</td><td>{e.author || '未署名'}</td><td>{e.edition || '—'}</td>
          <td><Badge tone={e.origin === '本地书单' ? 'gray' : 'blue'}>{e.origin}</Badge>
            {e.cachedAt&&<div className="sm muted">缓存 · {e.cachedAt}</div>}</td>
          <td>{e.id ? <div className="row gap wrap">
            {e.availableCount>0&&<button className="btn sm primary" onClick={()=>analyze(e.id)}>去拆书</button>}
            {e.reviewCount>0&&<button className="btn sm" onClick={()=>open(e.id,true)}>核对进度（{e.reviewCount}）</button>}
            <button className="btn sm" onClick={() => open(e.id)}>详情与授权</button>
            <button className="icon-btn" disabled={saving} aria-label="收藏" aria-pressed={e.star} onClick={() => bookmark([e])}><Star size={16} color="#a97a21" fill={e.star ? '#a97a21':'none'}/></button>
          </div> : <button className="btn sm" disabled={saving} onClick={() => bookmark([e])}>收藏到本地</button>}</td>
        </tr>)}</tbody>
      </table>}
    {draft && <Modal title="新建书目" onClose={() => setDraft(undefined)}
      footer={<button className="btn primary" disabled={saving||!draft.title.trim()} onClick={create}>保存并查看</button>}>
      {(['title','author','edition'] as const).map((field,i) => <label className="label" key={field}>{['书名','作者','版本或出版信息'][i]}
        <input className="input" maxLength={150} value={draft[field]} onChange={e => setDraft({...draft,[field]:e.target.value})}/></label>)}
    </Modal>}
    {detail && progressOnly && <Drawer title={detail.title+' · 核对进度'} width={480} sub="显示上次保存的进度及后来入库的素材卡。继续核对时会在本机重新分析。" onClose={close}>
      {!detail.reviewCount && <p role="status">暂无可用进度，请检查资料授权。</p>}
      {detail.sources.filter(s=>s.available && Object.keys(s.reviews).length).map(s=><section key={s.id} className="mt">
        <h4 style={{overflowWrap:'anywhere'}}>{s.name} · 共 {s.chapters.length} 章</h4>
        {kinds.filter(k=>s.reviews[k]).map(k=>{
          const r=s.reviews[k]
          const done=r.reviewed+r.saved
          const total=s.chapters.length-(r.failed??0)
          const counts={'待核对':r.failed===null?null:total-done,'已核实':r.reviewed,'已保存':r.saved,'失败':r.failed}
          return <article key={k} aria-label={k+'核对进度'} className="card col gap mt-sm">
            <div className="row wrap gap sp">
              <b>{k} · {total?'已核对 '+done+' / '+total+' 章':'暂无可核对章节'}</b>
              <button className="btn sm primary" onClick={()=>analyze(detail.id,s.id,r.token)}>继续核对「{k}」</button>
            </div>
            {total>0 && <div className="progress" aria-hidden="true"><i style={{width:100*done/total+'%'}}/></div>}
            <div className="row gap-sm wrap sm">
              {r.failed===null && <span>未核对或失败 {total-done}</span>}
              {Object.entries(counts).map(([state,count])=>count!==null &&
                <button key={state} className="btn sm" disabled={count<=0} aria-label={k+' · '+state+' '+count+' 章'}
                  onClick={()=>analyze(detail.id,s.id,r.token,state)}>{state} {count}</button>)}
            </div>
            <div className="sm" style={{overflowWrap:'anywhere'}}>上次查看 · {s.chapters[r.chapter]}</div>
            <div className="sm muted">{r.updated?'进度保存于 '+r.updated:'旧版进度未记录保存时间和失败章数'}</div>
          </article>
        })}
      </section>)}
    </Drawer>}
    {detail && !progressOnly && edit === undefined && !revoke && !training && <Drawer title={detail.title} sub={[detail.author,detail.edition,detail.origin].filter(Boolean).join(' · ')} onClose={close}
      footer={<button className="btn primary" onClick={() => setEdit(null)}><FileUp size={14}/>关联自有文本</button>}>
      {!detail.sources.length && <p className="callout info sm">目前仅有书目。关联已授权的文本后才可拆书。</p>}
      {detail.sources.map(s => <div key={s.id} className="card mt-sm">
        <h4>{s.name}</h4>
        <p className="sm muted mt-sm">{s.grant.holder} · {s.grant.basis}</p>
        {s.revoked ? <p className="sm mt-sm">已于 {s.revoked.slice(0,10)} 撤销</p> : <>
          <p className="sm mt-sm">{s.available ? `可分析 ${s.chapters.length} 章` : '本地许可不可用'} · {s.grant.expires || '长期'} · 素材卡 {s.notes} 张</p>
          <p className="sm muted mt-sm" style={{overflowWrap:'anywhere'}}>{s.grant.destination ? (s.grant.sendChapter ? '素材卡与单章正文 · ' : '仅素材卡与证据 · ')+s.grant.destination : '禁止外发'}</p>
          {s.available && Object.keys(s.reviews).length>0 && <div className="row gap wrap mt-sm">
            {kinds.filter(k=>s.reviews[k]).map(k=><button key={k} className="btn sm" onClick={()=>analyze(detail.id,s.id,s.reviews[k].token)}>继续核对「{k}」</button>)}
          </div>}
          <div className="row gap wrap mt">
            <button className="btn sm primary" disabled={!s.available} onClick={() => analyze(detail.id,s.id)}>拆书分析</button>
            {s.grant.training && <button className="btn sm" disabled={!s.available} onClick={() => prepareTraining(s)}>训练数据</button>}
            <button className="btn sm" onClick={() => setEdit(s)}>更新许可</button>
            <button className="btn sm" disabled={busy} onClick={async () => {
              setBusy(true)
              try { setRevoke({...s,...await api.PreviewRevokeGrant(book,s.id,s.revision)}) }
              catch(e){showToast(String(e))}
              finally{setBusy(false)}
            }}>撤销</button>
          </div>
        </>}
      </div>)}
    </Drawer>}
    {training && <Modal title="本地训练数据" onClose={() => setTraining(undefined)}
      footer={<><button className="btn" onClick={() => setTraining(undefined)}>关闭</button>
        <button className="btn primary" disabled={busy || !training.source.grant.export} onClick={exportTraining}>另存为 JSONL</button></>}>
      <h4>{training.source.name} · {training.count} 条样本</h4>
      <p className="sm mt">每个非空章节生成一条记录，text 字段仅含正文，段落以换行分隔。首条样本节选如下。</p>
      <p className="card mt sm" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{training.sample}</p>
      <p className="callout warn sm mt">{training.source.grant.export ? '导出的文件需自行保管，撤销授权后仍会保留。' : '当前许可仅允许本地处理，导出需另行授权。'}不会上传资料或启动模型训练。</p>
    </Modal>}
    {edit !== undefined && detail && <GrantEditor source={edit} entry={detail.id} close={() => setEdit(undefined)} saved={() => {setEdit(undefined);open(detail.id)}} />}
    {revoke && <Confirm title="撤销授权并清理资料" body={<>将删除「{revoke.name}」的本地正文、全部核对进度和 {revoke.notes} 张相关素材卡，旧预览随即失效。原文件不受影响。已发出的内容无法撤回。请在两分钟内确认。</>} confirmText="撤销并删除" onClose={() => setRevoke(undefined)}
      onConfirm={async () => {try { await api.RevokeGrant(book,revoke.id,revoke.revision,revoke.token); await open(detail.id); showToast('授权已撤销') } catch(e) {showToast(String(e))}}} />}
  </>
}

function GrantEditor({entry,source,close,saved}:{entry:string,source:Source|null,close:()=>void,saved:()=>void}) {
  const {book,showToast} = useApp()
  const [g,set] = useState(source?.grant || grant)
  const [file,setFile] = useState<File>()
  const [providers,setProviders] = useState<string[]>([])
  const [busy,setBusy] = useState(false)
  useEffect(() => { api.ListProviders().then((items:any[]) => setProviders(items.map(p => p.url+' · '+p.model))).catch(() => showToast('未能读取模型，仍可本地分析')) },[])
  const save = async () => {
    setBusy(true)
    try {
      if (source) await api.UpdateGrant(book,source.id,source.revision,g)
      else {
        if (!file || file.size > 8*1024*1024 || !/\.(txt|md)$/i.test(file.name)) throw Error('请选择 8 MiB 以内的 TXT 或 Markdown 文件')
        const text = new TextDecoder('utf-8',{fatal:true}).decode(await file.arrayBuffer())
        await api.AttachSource(book,entry,file.name,text,g)
      }
      saved()
    } catch(e) { showToast(e instanceof TypeError ? '请检查文件是否为 UTF-8 文本' : String(e)) }
    finally {setBusy(false)}
  }
  return <Modal title={source ? '更新授权' : '资料导入与授权'} onClose={close}
    footer={<><button className="btn" onClick={close}>取消</button>
      <button className="btn primary" disabled={busy || !g.holder.trim() || !g.basis.trim() || (!source && (!file || !g.local))} onClick={save}>{source?'更新许可':'确认入库'}</button></>}>
    {source ? <b>{source.name}</b> : <label className="label">UTF-8 文本，最大 8 MiB，按“第一章”或 Markdown 标题切分
      <input className="input" type="file" accept=".txt,.md" onChange={e => setFile(e.target.files?.[0])}/></label>}
    {source && <p className="callout warn sm mt">更新许可会清除这份资料的所有核对进度，已保存的素材卡会保留。</p>}
    <div className="grid g2">
      <label className="label">权利人<input className="input" maxLength={120} value={g.holder} onChange={e=>set({...g,holder:e.target.value})}/></label>
      <label className="label">授权截止日，留空为长期<input type="date" className="input" value={g.expires} onChange={e=>set({...g,expires:e.target.value})}/></label>
    </div>
    <label className="label">许可依据<input className="input" placeholder="自有原稿、书面授权或开放许可等" maxLength={300} value={g.basis} onChange={e=>set({...g,basis:e.target.value})}/></label>
    <label className="label">允许发送素材卡及证据的模型
      <select className="select" value={g.destination} onChange={e=>set({...g,destination:e.target.value,sendChapter:false})}>
        <option value="">禁止外发</option>
        {[...new Set([...providers,g.destination])].filter(Boolean).map(p=><option key={p}>{p}</option>)}
      </select>
    </label>
    <div className="col gap mt">
      <label className="check"><input type="checkbox" checked={g.local} onChange={e=>set({...g,local:e.target.checked})}/>允许本地分章、分析和检索</label>
      <label className="check"><input type="checkbox" disabled={!g.destination} checked={g.sendChapter} onChange={e=>set({...g,sendChapter:e.target.checked})}/>允许向上述模型发送单章正文拆书，每次预览确认</label>
      <label className="check"><input type="checkbox" checked={g.training} onChange={e=>set({...g,training:e.target.checked})}/>允许在本机整理训练数据，不启动训练</label>
      <label className="check"><input type="checkbox" checked={g.export} onChange={e=>set({...g,export:e.target.checked})}/>允许导出，另有训练许可时可另存训练数据</label>
      <p className="sm muted">导入文件仅保存在本作品的本地资料库中，不随作品备份或导出。撤销后将清理关联资料和素材卡。</p>
    </div>
  </Modal>
}
