import { useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Drawer } from '../../ui'
import { worlds, layers, phases, sectionOptions, choices } from '../shared/storyOptions'

const methods = { 人物:'SaveCharacter', 事件:'SaveEvent', 关系:'SaveRelation', 路线:'SaveRoute', 伏笔:'SaveClue', 事实:'SaveFact' }

export function EntryForm({entry,nodes,current,close,busy,evidence,act,focus}:any) {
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
      {field('name',e.kind==='关系'?'关系类型（如归属、隶属、习得、克制、导致）':e.kind==='路线'?'交通方式':'名称')}
      {author&&e.kind==='关系'&&<p className="sm muted">用单向“导致”连接前因事件和结果事件，用“习得”连接人物和技能或境界。审稿时可核对事件顺序和人物成长。</p>}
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
      {author&&e.kind==='人物'&&<p className="sm muted">另起一行写“行为底线：不说谎、绝不弃船”，审稿时会核对人物姓名或别名后的动作。另起一行写“变化原因：”及缘由，成长对比会单独显示。可绑定触发事件所在段落。</p>}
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
