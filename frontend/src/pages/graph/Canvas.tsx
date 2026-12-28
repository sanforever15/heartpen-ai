export function Canvas({nodes,edges,select,zoom,setZoom}:any){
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
