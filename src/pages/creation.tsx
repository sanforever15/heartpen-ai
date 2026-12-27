import { useEffect, useMemo, useRef, useState } from 'react'
import { Plus, Search, Upload, Download, History, PanelLeft, PanelRight, ShieldCheck, FileCheck2, Archive, ChevronUp, ChevronDown, Wand2, ListChecks, Lock, DatabaseBackup, RotateCcw, Trash2 } from 'lucide-react'
import { useApp } from '../store'
import { VOLUMES, OUTLINE, CHAPTER_TITLE, ARCHIVED, SEED_FACTS } from '../data'
import { Badge, Empty, Modal, PageHead, Tabs } from '../ui'
import { ChatPanel } from './ai'
import { countWords, diffParas } from '../util'
import { api } from '../desktop'

/* ---------------- C01 作品书架 ---------------- */
export function Bookshelf() {
  const { books, setBooks, setBook, go, open, showToast } = useApp()
  const [tab, setTab] = useState('recent')
  const [q, setQ] = useState('')
  const [mode, setMode] = useState('全部')
  const [creating, setCreating] = useState(false)
  const [importing, setImporting] = useState(false)
  const [arch, setArch] = useState(ARCHIVED)

  const list = books.filter((b: any) => (!q || b.title.includes(q)) && (mode === '全部' || b.mode === mode))
  const sorted = tab === 'recent' ? list.slice(0, 3) : list

  const cont = (b: any) => { setBook(b.id); go('C03'); if (b.locked) showToast('该作品被另一窗口占用,已只读打开') }

  return (
    <>
      <PageHead title="作品书架" desc="离线也能使用。删除的作品先进入回收站,永久删除需二次确认。"
        actions={<>
          <button className="btn" onClick={() => open('backup')}><DatabaseBackup size={15} />备份与恢复</button>
          <button className="btn" onClick={() => setImporting(true)}><Upload size={15} />导入旧稿</button>
          <button className="btn primary" onClick={() => setCreating(true)}><Plus size={15} />新建作品</button>
        </>} />
      <div className="row sp wrap gap" style={{ marginBottom: 16 }}>
        <Tabs items={[['recent', '最近编辑'], ['all', '全部作品'], ['arch', '归档与回收站']]} value={tab} onChange={setTab} />
        {tab !== 'arch' && (
          <div className="row gap">
            <div className="row" style={{ position: 'relative' }}>
              <Search size={14} style={{ position: 'absolute', left: 10, color: 'var(--muted)' }} />
              <input className="input" style={{ paddingLeft: 30, width: 200 }} placeholder="搜索书名" value={q} onChange={(e) => setQ(e.target.value)} aria-label="搜索书名" />
            </div>
            <select className="select" style={{ width: 110 }} value={mode} onChange={(e) => setMode(e.target.value)} aria-label="篇幅">
              {['全部', '短篇', '中长篇', '长篇'].map((m) => <option key={m}>{m}</option>)}
            </select>
          </div>
        )}
      </div>

      {tab === 'arch' ? (
        arch.length === 0 ? <Empty title="这里是空的" desc="归档或删除的作品会出现在这里。" /> : (
          <table className="t">
            <thead><tr><th>作品</th><th>类型</th><th>字数</th><th>移入时间</th><th style={{ width: 200 }}>操作</th></tr></thead>
            <tbody>{arch.map((a) => (
              <tr key={a.id}><td><b>{a.title}</b></td><td><Badge tone={a.type === '回收站' ? 'red' : 'gray'}>{a.type}</Badge></td><td>{a.words.toLocaleString()}</td><td>{a.when}</td>
                <td className="row gap-sm">
                  <button className="btn sm" onClick={() => { setArch(arch.filter((x) => x.id !== a.id)); setBooks([...books, { id: a.id, title: a.title, genre: '已还原', mode: '中长篇', words: a.words, target: 100000, edited: '刚刚', cover: '#51473a', summary: '从' + a.type + '还原', locked: false }]); showToast(`《${a.title}》已还原至书架`) }}><RotateCcw size={13} />还原</button>
                  {a.type === '回收站' && <button className="btn sm danger" onClick={() => open('confirm', { title: '永久删除作品', danger: true, confirmText: '永久删除', body: <>将永久删除《{a.title}》及其 {a.words.toLocaleString()} 字正文、版本与会话。<br /><b>此操作无法撤销。</b></>, onConfirm: () => { setArch(arch.filter((x) => x.id !== a.id)); showToast(`已永久删除《${a.title}》`) } })}><Trash2 size={13} />永久删除</button>}
                </td></tr>))}
            </tbody>
          </table>)
      ) : sorted.length === 0 ? (
        books.length === 0 ? <Empty title="书架还是空的" desc="写第一部作品,或导入已有的 TXT / Markdown 旧稿。" action={<div className="row gap"><button className="btn primary" onClick={() => setCreating(true)}>写第一部作品</button><button className="btn" onClick={() => setImporting(true)}>导入旧稿</button></div>} />
          : <Empty title="没有符合条件的作品" action={<button className="btn" onClick={() => { setQ(''); setMode('全部') }}>清除筛选</button>} />
      ) : (
        <div className="grid ga" style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(380px, 1fr))' }}>
          {sorted.map((b: any) => (
            <div key={b.id} className="card hover book">
              <div className="cover" style={{ background: b.cover }}>{b.title}</div>
              <div className="info">
                <div className="row sp"><h4 style={{ margin: 0, fontSize: 17 }}>{b.title}</h4><div className="row gap-sm">{b.locked && <Badge tone="amber"><Lock size={10} /> 被占用</Badge>}<Badge>{b.mode}</Badge></div></div>
                <p className="muted sm">{b.genre}</p>
                <p className="sm" style={{ color: 'var(--ink2)' }}>{b.summary}</p>
                <div className="progress" title="目标进度"><i style={{ width: Math.min(100, (b.words / b.target) * 100) + '%' }} /></div>
                <div className="row sp sm muted"><span>{b.words.toLocaleString()} / {b.target.toLocaleString()} 字</span><span>最后修改 {b.edited}</span></div>
                <div className="row gap-sm" style={{ marginTop: 'auto' }}>
                  <button className="btn primary sm" onClick={() => cont(b)}>{b.locked ? '只读打开' : '继续写作'}</button>
                  <button className="btn sm" onClick={() => { setBooks(books.filter((x: any) => x.id !== b.id)); setArch([{ id: b.id, title: b.title, words: b.words, when: '刚刚移入', type: '归档' }, ...arch]); showToast(`《${b.title}》已归档`) }}><Archive size={13} />归档</button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
      {creating && <NewBook onClose={() => setCreating(false)} />}
      {importing && <ImportPreview onClose={() => setImporting(false)} />}
    </>
  )
}

/* C02 */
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

/* C06 */
function ImportPreview({ onClose }: { onClose: () => void }) {
  const { showToast } = useApp()
  const [enc, setEnc] = useState('UTF-8')
  const [rule, setRule] = useState('第X章')
  const garbled = enc !== 'UTF-8'
  const none = rule === '不分章(单篇)'
  return (
    <Modal title="导入旧稿预览" width={640} onClose={onClose} footer={<><button className="btn" onClick={onClose}>取消</button><button className="btn primary" onClick={() => { onClose(); showToast('已创建新作品《旧稿·山海谣》,原文件保持不变') }}>确认创建新作品</button></>}>
      <div className="callout info"><FileCheck2 size={15} /><div>山海谣_旧稿.txt · 224 KB。导入会生成新作品,原文件不会被修改。</div></div>
      <div className="grid g2">
        <div><label className="label">文件编码</label><select className="select" value={enc} onChange={(e) => setEnc(e.target.value)}><option>UTF-8</option><option>GBK</option><option>Big5</option></select></div>
        <div><label className="label">分章规则</label><select className="select" value={rule} onChange={(e) => setRule(e.target.value)}><option>第X章</option><option>Chapter N</option><option>不分章(单篇)</option></select></div>
      </div>
      {garbled && <div className="callout warn mt-sm">当前编码下样例出现乱码,请重选编码。</div>}
      <label className="label">识别结果</label>
      {none ? <div className="callout warn">未识别目录时可按单篇导入:全文作为一个章节。</div> : (
        <table className="t"><thead><tr><th>章节</th><th>字数</th><th>开头样例</th></tr></thead><tbody>
          {['第一章 渡口', '第二章 青鸟', '第三章 归墟'].map((c, i) => <tr key={c}><td>{c}</td><td>{[3210, 2980, 3544][i]}</td><td className="muted">{garbled ? '����ǰ��̶���…' : '山海间有一渡口,名唤…'}</td></tr>)}
        </tbody></table>)}
    </Modal>
  )
}

/* ---------------- C03 章节写作台 ---------------- */
export function WritingDesk() {
  const a = useApp()
  const { book, books, paras, setParas, editorKey, setSel, sel, saveState, setSaveState, setSavedAt, saveManual, go, open, chapterStatus, setChapterStatus, versions, showToast } = a
  const ref = useRef<HTMLDivElement>(null)
  const [tree, setTree] = useState(true)
  const [chat, setChat] = useState(true)
  const [exporting, setExporting] = useState(false)
  const [query, setQuery] = useState('')
  const bookInfo = books.find((b: any) => b.id === book)
  const isDemo = book === 'b1'
  const readonly = !!bookInfo?.locked

  useEffect(() => {
    const el = ref.current!
    document.execCommand('defaultParagraphSeparator', false, 'p')
    el.innerHTML = ''
    paras.forEach((t) => { const p = document.createElement('p'); p.textContent = t; if (!t) p.innerHTML = '<br>'; el.appendChild(p) })
  }, [editorKey])

  useEffect(() => {
    const k = (e: KeyboardEvent) => { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') { e.preventDefault(); a.saveManual() } }
    window.addEventListener('keydown', k)
    return () => window.removeEventListener('keydown', k)
  })

  const onInput = () => {
    // 切页会卸载编辑器，输入时就把最新正文交给当前会话。
    const lines = Array.from(ref.current!.childNodes, node => node.textContent ?? '')
    setParas(lines.length ? lines : [''])
    setSavedAt('今天 ' + new Date().toTimeString().slice(0, 5))
  }
  const grab = () => {
    const s = window.getSelection(); const el = ref.current
    if (!s || s.isCollapsed || !el || !el.contains(s.anchorNode)) return
    const kids = Array.from(el.children)
    const idx = (n: Node | null) => { let x: any = n instanceof Element ? n : n?.parentElement; while (x && x.parentElement !== el) x = x.parentElement; return x ? kids.indexOf(x) : -1 }
    const i = idx(s.anchorNode), j = idx(s.focusNode)
    if (i < 0 || j < 0) return
    setSel({ text: s.toString(), start: Math.min(i, j), end: Math.max(i, j) })
  }
  const pickTail = () => { const n = paras.length; setSel({ text: paras.slice(n - 2).join('\n'), start: n - 2, end: n - 1 }); setChat(true); showToast('已选中最后两段(约 600 字)') }
  const words = countWords(paras)
  const rev = versions[0]?.id

  return (
    <div className={`desk ${tree ? '' : 'no-tree'} ${chat ? '' : 'no-chat'}`}>
      {tree && (
        <aside className="tree" aria-label="卷章目录">
          {isDemo ? VOLUMES.map((v) => (
            <div key={v.id}><h5>{v.title}</h5>
              {v.chapters.map((c) => (
                <button key={c.no} className={c.no === 12 ? 'on' : ''} onClick={() => c.no === 12 ? null : showToast(`原型仅为第 12 章填充了正文(${c.status})`)}>
                  <span>第{c.no}章 {c.title}</span><span className="xs muted">{c.status === '定稿' ? '定' : c.status === '计划' ? '划' : '草'}</span>
                </button>))}
            </div>)) : <div><h5>第一卷</h5><button className="on"><span>第1章 未命名</span><span className="xs muted">草</span></button></div>}
          <div className="row gap-sm" style={{ padding: 8 }}><button className="btn sm" onClick={() => go('C04')}>大纲与目录</button><button className="btn sm" onClick={() => showToast('已新增空白章节(原型示意)')}><Plus size={12} />章节</button></div>
        </aside>)}

      <section className="editor-wrap">
        <div className="ed-tool">
          <button className="icon-btn" title="目录" aria-label="切换目录" onClick={() => setTree(!tree)}><PanelLeft size={16} /></button>
          <div className="row" style={{ position: 'relative' }}><Search size={13} style={{ position: 'absolute', left: 8, color: 'var(--muted)' }} /><input className="input" style={{ width: 150, paddingLeft: 26, padding: '3px 8px 3px 26px' }} placeholder="查找" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="查找" onKeyDown={(e) => { if (e.key === 'Enter' && !e.nativeEvent.isComposing) { const hit = paras.findIndex((p) => query && p.includes(query)); showToast(hit < 0 ? '未找到' : `在第 ${hit + 1} 段找到“${query}”`) } }} /></div>
          <button className="btn sm" onClick={pickTail}>选中末两段</button>
          <button className="btn sm" onClick={() => go('C05')}><History size={13} />历史版本 {rev}</button>
          <button className="btn sm" onClick={() => go('M04')}><ShieldCheck size={13} />核对本章</button>
          <button className="btn sm" onClick={() => setExporting(true)}><Download size={13} />导出</button>
          <span className="grow" />
          <button className="btn sm" onClick={saveManual}>保存 <span className="xs muted">Ctrl+S</span></button>
          <button className="btn sm primary" onClick={() => open('finalize')}>定稿本章</button>
          <button className="icon-btn" title="AI 助手" aria-label="切换 AI 助手" onClick={() => setChat(!chat)}><PanelRight size={16} /></button>
        </div>
        {readonly && <div className="callout warn" style={{ margin: '10px 18px 0' }}><Lock size={15} />该作品正被另一窗口写入,当前为只读。关闭其他窗口后可重新打开。</div>}
        {saveState === 'failed' && <div className="callout bad" style={{ margin: '10px 18px 0' }}>尚未保存,请另存副本。原文仍保留在编辑器中。<button className="btn sm" onClick={() => setSaveState('saved')}>另存副本</button></div>}
        <div className="ed-scroll">
          <div className="page-sheet">
            <div className="ed-title">{isDemo ? CHAPTER_TITLE : '第一章 未命名'}</div>
            {paras.length === 1 && !paras[0] && <p className="muted sm" style={{ marginBottom: 10 }}>空章。直接开始输入;不配置模型也可以写作。</p>}
            <div ref={ref} key={editorKey} className="ed-body" contentEditable={!readonly} suppressContentEditableWarning onInput={onInput} onMouseUp={grab} onKeyUp={grab} role="textbox" aria-multiline="true" aria-label="章节正文" spellCheck={false} />
          </div>
        </div>
        <div className="ed-status">
          <span>{words.toLocaleString()} 字</span><span>视角:{a.observer === '作者' ? '沈砚(第三人称限知)' : a.observer}</span>
          <span>状态:{chapterStatus}</span><span>基于 {rev ?? '—'}</span><span className="grow" />
          {sel && <span>已选 {sel.text.replace(/\s/g, '').length} 字 · 第 {sel.start + 1}–{sel.end + 1} 段</span>}
        </div>
      </section>

      {chat && <ChatPanel onOpenFull={() => go('A01')} />}
      {exporting && <ExportModal onClose={() => setExporting(false)} />}
    </div>
  )
}

/* C07 */
function ExportModal({ onClose }: { onClose: () => void }) {
  const { showToast, prefs } = useApp()
  const [fmt, setFmt] = useState('Markdown')
  const [sess, setSess] = useState(false)
  return (
    <Modal title="导出作品" onClose={onClose} footer={<><button className="btn" onClick={onClose}>取消</button><button className="btn primary" onClick={() => { onClose(); showToast(`已导出到 ${prefs.backupPath}`) }}>导出</button></>}>
      <label className="label" style={{ marginTop: 0 }}>范围</label>
      <select className="select"><option>全书(第 1–12 章)</option><option>第一卷</option><option>仅当前章节</option></select>
      <label className="label">格式</label>
      <Tabs items={[['TXT', 'TXT'], ['Markdown', 'Markdown'], ['完整归档', '完整归档']]} value={fmt} onChange={setFmt} />
      {fmt === '完整归档' && <div className="callout warn mt-sm">归档含章节、人物、地图、关系与证据。附件《雾港底图.png》授权为“仅限本机”,无法迁移,已自动排除。</div>}
      <label className="check mt"><input type="checkbox" checked={sess} onChange={(e) => setSess(e.target.checked)} /><span>包含 AI 会话<br /><span className="muted sm">默认不选,会话可能包含未采纳的推断。</span></span></label>
      <label className="label">目标位置</label><input className="input" defaultValue={prefs.backupPath} />
    </Modal>
  )
}

/* ---------------- C04 大纲与目录 ---------------- */
export function Outline() {
  const { showToast, open } = useApp()
  const flat = VOLUMES.flatMap((v) => v.chapters.map((c) => ({ ...c, vol: v.title })))
  const [rows, setRows] = useState(flat)
  const [moved, setMoved] = useState<number[]>([])
  const move = (i: number, d: number) => {
    const j = i + d; if (j < 0 || j >= rows.length) return
    const doIt = () => { const n = [...rows];[n[i], n[j]] = [n[j], n[i]]; setRows(n); setMoved((m) => [...new Set([...m, rows[i].no, rows[j].no])]); showToast('顺序已调整,受影响章节已标记待复核') }
    open('confirm', { title: '调整章节顺序', danger: false, confirmText: '确认调整', body: <>将把“第{rows[i].no}章 {rows[i].title}”{d < 0 ? '上移' : '下移'}一位。<br />预览影响:伏笔“师父坟前的半旧信物”埋设/回收次序、时间线 1 处。章节稳定 ID 保持不变。</>, onConfirm: doIt })
  }
  return (
    <>
      <PageHead title="大纲与目录" desc="计划与已定稿分列。拖动排序可用上下按钮替代,改序前预览影响。" actions={<><button className="btn" onClick={() => showToast('拆章前会预览影响(原型示意)')}>拆分章节</button><button className="btn" onClick={() => showToast('插入新章前会预览影响(原型示意)')}><Plus size={14} />插入章节</button></>} />
      <div className="card" style={{ marginBottom: 14 }}><h4>总纲</h4><p className="sm" style={{ color: 'var(--ink2)' }}>港城守夜人沈砚,在潮雾与旧怨之间守住雾港;同伴陆遥的暗中抉择,将改写两人的承诺。</p></div>
      <table className="t">
        <thead><tr><th style={{ width: 54 }}>顺序</th><th>章节</th><th>场景目标(章纲)</th><th>计划字数</th><th>已写</th><th>状态</th></tr></thead>
        <tbody>
          {rows.map((c, i) => (
            <tr key={c.no}>
              <td><div className="row"><button className="icon-btn" aria-label="上移" onClick={() => move(i, -1)}><ChevronUp size={15} /></button><button className="icon-btn" aria-label="下移" onClick={() => move(i, 1)}><ChevronDown size={15} /></button></div></td>
              <td><b>第{c.no}章 {c.title}</b><div className="xs muted">{c.vol}</div></td>
              <td>{OUTLINE[c.no]?.goal ?? <span className="muted">(待补充)</span>}</td>
              <td>{OUTLINE[c.no]?.plan?.toLocaleString() ?? '—'}</td>
              <td>{c.status === '定稿' ? c.words.toLocaleString() : c.status === '草稿' ? '写作中' : '—'}</td>
              <td><Badge tone={c.status === '定稿' ? 'green' : c.status === '草稿' ? 'amber' : 'gray'}>{c.status}</Badge> {moved.includes(c.no) && <Badge tone="red">待复核</Badge>}</td>
            </tr>))}
        </tbody>
      </table>
    </>
  )
}

/* ---------------- C05 版本对比与恢复 ---------------- */
export function Versions() {
  const { versions, paras, restoreVersion, go, open, facts, saveManual, showToast } = useApp()
  const [leftId, setLeftId] = useState(versions[1]?.id ?? versions[0]?.id)
  const [rightId, setRightId] = useState('current')
  const left = versions.find((v: any) => v.id === leftId) ?? versions[0]
  const right = rightId === 'current' ? { id: '当前稿', paras } : versions.find((v: any) => v.id === rightId)
  const diff = useMemo(() => (left && right ? diffParas(left.paras, right.paras) : []), [left, right])
  const [skip, setSkip] = useState<number[]>([]) // 勾选恢复的变更项
  const [restoreSet, setRestoreSet] = useState<number[]>([])
  useEffect(() => setRestoreSet([]), [leftId, rightId])

  if (versions.length < 2) return (
    <Empty title="仅有一个版本" desc="继续写作后保存新版本,即可在这里比较与恢复。" action={<button className="btn primary" onClick={() => { saveManual() }}>保存新版本</button>} />
  )
  const changes = diff.map((d: any, i: number) => ({ ...d, i })).filter((d: any) => d.t !== 'same')
  const partial = () => {
    const out: string[] = []
    diff.forEach((d: any, i: number) => {
      if (d.t === 'same') out.push(d.text)
      else if (d.t === 'del') { if (restoreSet.includes(i)) out.push(d.text) }
      else if (!restoreSet.includes(i)) out.push(d.text)
    })
    return out
  }
  const affected = facts.filter((f: any) => f.chapter === 12 || f.status === 'pending')
  const doRestore = (partialMode: boolean) => open('confirm', {
    title: partialMode ? '局部恢复所选段落' : `整章恢复为 ${left.id}`, danger: false, confirmText: '恢复为新版本',
    body: <>恢复结果将保存为<b>新版本</b>,不会覆盖后来的手稿。<br />需要复核的记忆:{affected.length ? affected.map((f: any) => f.text).join(';') : '无'}。</>,
    onConfirm: () => { restoreVersion(left, partialMode ? partial() : undefined); go('C03'); showToast('已恢复并保存为新版本') },
  })

  return (
    <>
      <PageHead title="版本对比与恢复" desc="恢复结果始终作为新版本保存,并列出需要复核的记忆。" actions={<button className="btn" onClick={() => go('C03')}>返回写作台</button>} />
      <div className="split">
        <div className="card" style={{ padding: 10 }}>
          <h5 style={{ padding: '4px 8px 8px', fontSize: 13 }}>第 12 章 · 版本时间线</h5>
          <div className="side-list">
            {versions.map((v: any) => (
              <button key={v.id} className={leftId === v.id ? 'on' : ''} onClick={() => setLeftId(v.id)}>
                <span><b>{v.id}</b> <span className="muted sm">{v.time}</span><br /><span className="sm muted">{v.source} · {v.note}</span></span>
                {v.id === versions[0].id && <Badge tone="green">最新</Badge>}
              </button>))}
          </div>
        </div>
        <div>
          <div className="row gap wrap" style={{ marginBottom: 12 }}>
            <label className="sm muted">比较 <select className="select" style={{ width: 'auto', display: 'inline-block' }} value={leftId} onChange={(e) => setLeftId(e.target.value)}>{versions.map((v: any) => <option key={v.id}>{v.id}</option>)}</select></label>
            <span className="muted">与</span>
            <select className="select" style={{ width: 'auto' }} value={rightId} onChange={(e) => setRightId(e.target.value)} aria-label="对比对象"><option value="current">当前稿</option>{versions.map((v: any) => <option key={v.id}>{v.id}</option>)}</select>
            <span className="grow" />
            <button className="btn" disabled={rightId !== 'current' || !restoreSet.length} onClick={() => doRestore(true)}>{rightId !== 'current' ? '局部恢复需对比当前稿' : `局部恢复所选(${restoreSet.length})`}</button>
            <button className="btn primary" onClick={() => doRestore(false)}>整章恢复 {left.id}</button>
          </div>
          {changes.length === 0 ? <div className="callout ok">两个版本正文完全一致。</div> : (
            <div className="grid g2" style={{ gap: 0, border: '1px solid var(--line)', borderRadius: 10, overflow: 'hidden', background: 'var(--card)' }}>
              <h5 style={{ padding: '8px 14px', background: '#f1ebdc', fontFamily: 'var(--sans)', fontSize: 12 }}>{left.id} · {left.time}</h5>
              <h5 style={{ padding: '8px 14px', background: '#f1ebdc', fontFamily: 'var(--sans)', fontSize: 12 }}>{right?.id}</h5>
              {diff.map((d: any, i: number) => (
                <FragmentRow key={i} d={d} i={i} checked={restoreSet.includes(i)} canPick={rightId === 'current'} onPick={() => setRestoreSet((s) => (s.includes(i) ? s.filter((x) => x !== i) : [...s, i]))} />
              ))}
            </div>)}
        </div>
      </div>
    </>
  )
}
function FragmentRow({ d, i, checked, canPick, onPick }: any) {
  const label = d.t === 'del' ? '仅此版本有(恢复后会加回)' : '当前稿新增(勾选后移除)'
  return (
    <>
      <div className={`dp ${d.t === 'del' ? 'del' : d.t === 'add' ? 'dim' : ''}`}>
        {d.t !== 'add' ? d.text : <span className="muted sm">(此处无对应段落)</span>}
      </div>
      <div className={`dp ${d.t === 'add' ? 'add' : d.t === 'del' ? 'dim' : ''}`}>
        {d.t !== 'del' ? d.text : <span className="muted sm">(此处无对应段落)</span>}
        {d.t !== 'same' && canPick && <label className="check sm" style={{ marginTop: 6, fontFamily: 'var(--sans)' }}><input type="checkbox" checked={checked} onChange={onPick} />{label}</label>}
      </div>
    </>
  )
}
