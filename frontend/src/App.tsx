import { lazy, Suspense } from 'react'
import { BookOpenText, MessageSquareText, Globe2, Users, Share2, Library, Brain, Cpu, Settings, WifiOff, Wifi, Check, Loader2, AlertTriangle } from 'lucide-react'
import { MODULES, BOOKS } from './data'
import { useApp } from './store'
import { Empty } from './ui'
import { Bookshelf, WritingDesk, Outline, Versions } from './pages/creation/Demo'
import { ChatPage, ReviewPage, PlotPage, PreviewDrawer } from './pages/ai/Demo'
import { WorldOverview, WorldHistory, WorldMap, PowerSystem } from './pages/world/Demo'
import { Roster, Profile, Growth } from './pages/people/Demo'
import { GraphPage, GraphList } from './pages/graph/Demo'
import { SearchPage, AnalysisPage, CardsPage } from './pages/library/Demo'
import { Summaries, Foreshadows, Consistency } from './pages/memory/Demo'
import { Providers, TaskModels, Costs } from './pages/models/Demo'
import { SettingsModal, BackupModal, EvidenceDrawer, FinalizeDrawer, ConfirmHost } from './pages/shared/Dialogs'

import { DesktopBookshelf } from './pages/creation/Bookshelf'
import { DesktopWritingDesk } from './pages/creation/WritingDesk'
import { DesktopOutline } from './pages/creation/Outline'
import { DesktopVersions } from './pages/creation/Versions'
import { DesktopAI } from './pages/ai/Chat'
import { DesktopProviders } from './pages/models/Providers'
import { DesktopCosts } from './pages/models/Costs'
import { Catalog } from './pages/library/Catalog'
import { DesktopStory } from './pages/shared/StoryWorkspace'
import { DesktopSettings } from './pages/shared/Settings'

const Analysis = lazy(() => import('./pages/library/Analysis').then(m => ({ default: m.Analysis })))
const Cards = lazy(() => import('./pages/library/Cards').then(m => ({ default: m.Cards })))
const ICONS: Record<string, any> = { creation: BookOpenText, ai: MessageSquareText, world: Globe2, people: Users, graph: Share2, library: Library, memory: Brain, models: Cpu }

const VIEWS: Record<string, () => any> = {
  C01: Bookshelf, C03: WritingDesk, C04: Outline, C05: Versions,
  A01: ChatPage, A04: ReviewPage, A05: PlotPage,
  W01: WorldOverview, W03: WorldHistory, W04: WorldMap, W05: PowerSystem,
  H01: Roster, H02: Profile, H03: Growth,
  G01: GraphPage, G04: GraphList,
  L01: SearchPage, L04: AnalysisPage, L05: CardsPage,
  M01: Summaries, M03: Foreshadows, M04: Consistency,
  P01: Providers, P03: TaskModels, P04: Costs,
}
const DESKTOP_VIEWS: Record<string, () => any> = {
  C01: DesktopBookshelf, C03: DesktopWritingDesk, C04: DesktopOutline, C05: DesktopVersions,
  A01: DesktopAI, A04: DesktopAI, A05: DesktopAI,
  W01: DesktopStory, W03: DesktopStory, W04: DesktopStory, W05: DesktopStory,
  H01: DesktopStory, H02: DesktopStory, H03: DesktopStory,
  G01: DesktopStory, G04: DesktopStory,
  L01: Catalog,
  L04: () => <Suspense fallback={<p role="status">正在打开拆书分析…</p>}><Analysis /></Suspense>,
  L05: () => <Suspense fallback={<p role="status">正在打开素材卡…</p>}><Cards /></Suspense>,
  M01: DesktopStory, M02: DesktopStory, M03: DesktopStory, M04: DesktopStory,
  P01: DesktopProviders, P03: DesktopProviders, P04: DesktopCosts,
}
const NEEDS_BOOK = (code: string) => !['C01', 'P01', 'P03', 'P04'].includes(code)

export default function App() {
  const a = useApp()
  const { page, go, module, book, setBook, prefs, saveState, savedAt, observer, setObserver, viewChapter, setViewChapter, providers, ui, open, toast, setToast, undoCommit } = a
  const mod = MODULES.find((m) => m.id === module)!
  const View = (a.desktop ? DESKTOP_VIEWS : VIEWS)[page]
  const bookInfo = a.desktop ? a.project : BOOKS.find((b) => b.id === book)
  const connected = providers.filter((p: any) => p.status === 'ok' && !(prefs.offline && p.kind === '云端')).length
  const fullBleed = page === 'C03'

  return (
    <div className="app" style={{ ['--fs' as any]: prefs.fontSize + 'px', ['--lh' as any]: prefs.lineHeight }}>
      <nav className="nav" aria-label="一级导航">
        <div className="brand"><span className="seal">心</span><div><b>心笔AI</b><small>heartpen</small></div></div>
        <ul>
          {MODULES.map((m) => {
            const I = ICONS[m.id]
            return (
              <li key={m.id}>
                <button className={module === m.id ? 'on' : ''} onClick={() => go(m.pages[0][0])}>
                  <I size={17} /> <span>{m.name}</span>
                </button>
              </li>
            )
          })}
        </ul>
        <div className="nav-foot">
          <button onClick={() => open('settings')}><Settings size={16} /> 偏好与隐私</button>
          <div className="conn">
            {!a.desktop ? '浏览器演示 · 不落盘' : prefs.offline ? <><WifiOff size={13} /> 纯离线模式</> : <><Wifi size={13} /> {connected} 个已测试通道</>}
          </div>
        </div>
      </nav>

      <div className="main">
        <header className="topbar">
          <div className="crumb">
            {bookInfo ? (
              <>
                <b>《{bookInfo.title}》</b>
                <span className="muted">/ {mod.name} / {mod.pages.find((p) => p[0] === page)?.[1] ?? '审阅'}</span>
              </>
            ) : <span className="muted">未打开作品 · {mod.name}</span>}
          </div>
          <div className="top-ctl">
            {bookInfo && a.desktop ? (
              <label className="field-inline">章节
                <select style={{maxWidth:220}} value={a.chapter.id} onChange={e=>a.switchChapter(e.target.value)}>
                  {a.sections.map((s,i)=><option key={s.id} value={s.id}>{observer==='作者'?s.title:'第 '+(i+1)+' 章'}</option>)}
                </select>
              </label>
            ) : bookInfo && (
              <>
                <label className="field-inline">章节
                  <select value={viewChapter} onChange={(e) => setViewChapter(Number(e.target.value))}>
                    {[5, 9, 10, 11, 12, 13, 14, 15, 16, 18].map((n) => <option key={n} value={n}>第 {n} 章</option>)}
                  </select>
                </label>
                <label className="field-inline">视角
                  <select value={observer} onChange={(e) => setObserver(e.target.value)}>
                    <option>作者</option><option>读者</option><option>沈砚</option>
                  </select>
                </label>
              </>
            )}
            <span className={`savestate ${saveState}`}>
              {saveState === 'saved' && <><Check size={13} /> {a.desktop ? (book ? '已存本机 ' + savedAt : '本地书架') : '仅本次会话保留 ' + savedAt}</>}
              {saveState === 'typing' && <>输入中…</>}
              {saveState === 'saving' && <><Loader2 size={13} className="spin" /> 保存中</>}
              {saveState === 'failed' && <><AlertTriangle size={13} /> 尚未保存 <button className="btn sm" onClick={()=>a.run(a.flush)}>重试</button><button className="btn sm" onClick={a.copy}>另存</button></>}
            </span>
          </div>
        </header>

        <div className="subnav" role="tablist">
          {mod.pages.map(([code, name]) => (
            <button key={code} role="tab" aria-selected={page === code} className={page === code ? 'on' : ''} onClick={() => go(code)}>{name}</button>
          ))}
          {page === 'A04' && null}
        </div>

        <main className={`content ${fullBleed ? 'bleed' : ''}`}>
          {NEEDS_BOOK(page) && !book ? (
            <Empty title="请先选择一部作品" desc="该页面依据当前作品的章节与设定展示内容。可先从书架打开作品,也可以先去模型中心配置模型。"
              action={<div className="row gap">{!a.desktop && <button className="btn primary" onClick={() => setBook('b1')}>打开《雾港》</button>}<button className="btn" onClick={() => go('C01')}>前往书架</button><button className="btn" onClick={() => go('P01')}>配置模型</button></div>} />
          ) : !a.desktop && book && book !== 'b1' && !['creation', 'models'].includes(module) ? (
            <Empty title="这部作品还没有设定内容" desc="示例数据只在《雾港》中提供。可以切换到《雾港》体验完整流程。"
              action={<button className="btn primary" onClick={() => setBook('b1')}>切换到《雾港》</button>} />
          ) : <View key={a.desktop ? (module === 'models' ? page : book) : undefined} />}
        </main>
      </div>

      {ui.preview && <PreviewDrawer />}
      {ui.evidence && <EvidenceDrawer />}
      {ui.finalize && <FinalizeDrawer />}
      {ui.settings && (a.desktop ? <DesktopSettings /> : <SettingsModal />)}
      {a.busy && <div className="scrim" role="status"><span className="badge">正在处理…</span></div>}
      {ui.backup && <BackupModal />}
      <ConfirmHost />
      {toast && (
        <div className="toast" role="status">
          {toast.text}
          {toast.undo && <button onClick={undoCommit}>撤销</button>}
          <button className="x" onClick={() => setToast(null)} aria-label="关闭">×</button>
        </div>
      )}
    </div>
  )
}
