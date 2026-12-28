import { useState } from 'react'
import { ListChecks } from 'lucide-react'
import { useApp } from '../../store'
import { Modal, Tabs } from '../../ui'
import { api } from '../../desktop'

export function NewBook({ onClose, initial }: { onClose: () => void, initial?:any }) {
  const { books, setBooks, setBook, go, showToast,run,refresh,openBook } = useApp()
  const [f, setF] = useState(initial ?? { title: '', genre: '', summary: '', target: '300000', mode: '长篇' })
  const [tried, setTried] = useState(false)
  const target = Number(f.target)
  const titleErr = tried && !f.title.trim()
  const targetErr = tried && (isNaN(target) || target < 0)
  const dir: Record<string, string> = { 短篇: '单篇 / 场景,无需分卷', 中长篇: '阶段 → 章节 → 场景', 长篇: '卷 → 章 → 场景' }
  const submit = () => {
    setTried(true)
    if (!f.title.trim() || isNaN(target) || target < 0) return
    if(api) return run(async()=>{
      if(initial){await api.UpdateProject({...f,target});await refresh()}
      else await openBook((await api.CreateProject({...f,target})).id)
      onClose()
    })
    const id = 'n' + Date.now()
    setBooks([{ id, title: f.title.trim(), genre: f.genre || '未分类', mode: f.mode, words: 0, target, edited: '刚刚', cover: '#46506b', summary: f.summary || '(暂无梗概)', locked: false }, ...books])
    setBook(id); go('C03'); onClose(); showToast(`已创建《${f.title.trim()}》,不配置模型也可以直接写作`)
  }
  return (
    <Modal title={initial?'编辑作品':'新建作品'} onClose={onClose} footer={<><button className="btn" onClick={onClose}>取消</button><button className="btn primary" onClick={submit}>{initial?'保存':'创建并开始写作'}</button></>}>
      <label className="label" style={{ marginTop: 0 }}>书名 *</label>
      <input className={`input ${titleErr ? 'err' : ''}`} value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} placeholder="例如:雾港" />
      {titleErr && <div className="err-t">请填写书名</div>}
      <div className="grid g2">
        <div><label className="label">题材</label><input className="input" value={f.genre} onChange={(e) => setF({ ...f, genre: e.target.value })} placeholder="玄幻 / 悬疑 / 古风…" /></div>
        <div><label className="label">目标字数</label><input className={`input ${targetErr ? 'err' : ''}`} value={f.target} onChange={(e) => setF({ ...f, target: e.target.value })} />{targetErr && <div className="err-t">目标字数不能为负数</div>}</div>
      </div>
      <label className="label">梗概</label>
      <textarea className="textarea" value={f.summary} onChange={(e) => setF({ ...f, summary: e.target.value })} />
      <label className="label">篇幅模式</label>
      <Tabs items={[['短篇', '短篇'], ['中长篇', '中长篇'], ['长篇', '长篇']]} value={f.mode} onChange={(m) => setF({ ...f, mode: m })} />
      <div className="callout info mt-sm"><ListChecks size={15} /><div>目录预览:{dir[f.mode]}。切换篇幅只改变导航和默认提示,已写的原稿不会丢失。</div></div>
    </Modal>
  )
}
