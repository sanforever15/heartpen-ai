import { api } from '../../desktop'
import { useApp } from '../../store'
import { Confirm, Modal } from '../../ui'
import { choices } from '../shared/storyOptions'

export function MergeDialogs({merge,setMerge,undo,setUndo,people,position,busy,act}) {
  const {book,chapter,showToast}=useApp()
  const c=chapter.id
  return <>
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
      {merge.from&&<><p>来源档案 · {merge.from.detail} · 从本章到全书结尾共涉及 {merge.links} 条关联，跨章重复记录只计一次。请在两分钟内确认。</p>
        <label className="label">合并后别名<input className="input" value={merge.alias} onChange={ev=>setMerge({...merge,alias:ev.target.value})}/></label>
        <label className="label">保留档案<textarea className="textarea" value={merge.detail} onChange={ev=>setMerge({...merge,detail:ev.target.value})}/></label>
      </>}
    </Modal>}
  </>
}
