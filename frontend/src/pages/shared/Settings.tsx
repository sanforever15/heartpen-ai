import { useState } from 'react'
import { Modal, Toggle } from '../../ui'
import { useApp } from '../../store'
import { api } from '../../desktop'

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
