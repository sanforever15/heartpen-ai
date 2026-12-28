import { useApp } from '../../store'

export function WorldMap({map,edges,nodes,open,setEdit}) {
  const {observer,showToast}=useApp()
  const author=observer==='作者'
  const bg=map&&[...map].reverse().find((x:any)=>x.kind==='地图')
  const mapUpload=async(file:File)=>{
    if(!file)return
    if(file.size>5*1024*1024||!['image/png','image/jpeg'].includes(file.type)){showToast('请选择不超过 5 MB 的 PNG 或 JPEG 图片');return}
    const reader=new FileReader()
    reader.onload=()=>open('地图',{id:bg?.id,name:file.name,detail:reader.result})
    reader.onerror=()=>showToast('图片读取失败')
    reader.readAsDataURL(file)
  }
  return <>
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
  </>
}
