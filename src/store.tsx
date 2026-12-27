import { createContext, useCallback, useContext, useRef, useState, ReactNode } from 'react'
import { MODULES, CHAPTER_12, CHAPTER_12_R16, SEED_FACTS, PROVIDERS_SEED, BOOKS, EDGES, CARDS, Candidate } from './data'
import { clock } from './util'

export const Ctx = createContext<any>(null)
export const useApp = () => useContext(Ctx)

export const moduleOf = (code: string) => MODULES.find((m) => m.pages[0][0][0] === code[0])?.id || 'creation'

export type Version = { id: string; time: string; source: string; note: string; paras: string[] }

export function AppProvider({ children }: { children: ReactNode }) {
  const [page, setPage] = useState('C01')
  const [book, setBookRaw] = useState<string | null>(null)
  const [books, setBooks] = useState<any[]>(BOOKS)
  const docs = useRef<Record<string, { paras: string[]; versions: Version[] }>>({})
  const [paras, setParas] = useState<string[]>(CHAPTER_12)
  const [editorKey, setEditorKey] = useState(0)
  const [chapterStatus, setChapterStatus] = useState('草稿')
  const versions0: Version[] = [
    { id: 'r17', time: '昨天 22:14', source: '手写保存', note: '雨战初稿', paras: CHAPTER_12 },
    { id: 'r16', time: '昨天 20:02', source: '手写保存', note: '补写对白', paras: CHAPTER_12_R16 },
    { id: 'r15', time: '12-24 23:40', source: 'AI 采纳', note: '润色开篇', paras: CHAPTER_12.slice(0, 3) },
  ]
  const [versions, setVersions] = useState<Version[]>(versions0)
  const [sel, setSel] = useState<{ text: string; start: number; end: number } | null>(null)
  const [messages, setMessages] = useState<any[]>([])
  const [draft, setDraft] = useState({ task: '改写', text: '', refs: [] as string[], words: 600, perspective: '作者' })
  const [generating, setGenerating] = useState<any>(null)
  const [review, setReview] = useState<any>(null)
  const [facts, setFacts] = useState<any[]>(SEED_FACTS)
  const [rejected, setRejected] = useState<{ id: string; text: string }[]>([])
  const [lastCommit, setLastCommit] = useState<any>(null)
  const [providers, setProviders] = useState<any[]>(PROVIDERS_SEED)
  const [prefs, setPrefs] = useState({ fontSize: 17, lineHeight: 2, offline: false, confirmSend: true, backupPath: 'D:\\心笔备份' })
  const [observer, setObserver] = useState('作者')
  const [viewChapter, setViewChapter] = useState(12)
  const [person, setPerson] = useState('shen')
  const [saveState, setSaveState] = useState<'saved' | 'typing' | 'saving' | 'failed'>('saved')
  const [savedAt, setSavedAt] = useState('昨天 22:14')
  const [toast, setToast] = useState<{ text: string; undo?: boolean } | null>(null)
  const [ui, setUi] = useState<Record<string, any>>({})
  const [edges, setEdges] = useState<any[]>(EDGES)
  const [graphF, setGraphF] = useState({ layers: ['人际', '势力', '背景', '技能克制'], focus: '', q: '', zoom: 1 })
  const [lib, setLib] = useState<{ fav: string[]; cloud: Record<string, boolean>; imported: string[] }>({ fav: [], cloud: {}, imported: ['lb1', 'lb4'] })
  const [cards, setCards] = useState<any[]>(CARDS)
  const [budget, setBudget] = useState({ limit: 200, hard: true })
  const toastTimer = useRef<any>(null)

  const open = useCallback((k: string, v: any = true) => setUi((u) => ({ ...u, [k]: v })), [])
  const close = useCallback((k: string) => setUi((u) => ({ ...u, [k]: null })), [])
  const go = useCallback((code: string) => setPage(code), [])
  const showToast = useCallback((text: string, undo = false) => {
    setToast({ text, undo })
    clearTimeout(toastTimer.current)
    toastTimer.current = setTimeout(() => setToast(null), 6000)
  }, [])
  const remount = () => setEditorKey((k) => k + 1)
  const setBook = (id: string | null) => {
    if (id === book) return
    if (book) docs.current[book] = { paras, versions }
    if (id) {
      const d = docs.current[id]
      if (d) { setParas(d.paras); setVersions(d.versions) }
      else if (id === 'b1') { setParas(CHAPTER_12); setVersions(versions0) }
      else { setParas(['']); setVersions([]) }
      setSel(null); setMessages([]); remount()
    }
    setBookRaw(id)
  }

  const addVersion = (p: string[], source: string, note: string) => {
    const n = versions[0] ? Number(versions[0].id.slice(1)) + 1 : 1
    const v = { id: 'r' + n, time: '今天 ' + clock(), source, note, paras: p }
    setVersions((vs) => [v, ...vs])
    return v
  }

  const saveManual = () => {
    addVersion(paras, '手写保存', '手动保存')
    setSaveState('saved')
    setSavedAt('今天 ' + clock())
    showToast('已保存为新版本')
  }

  const restoreVersion = (v: Version, picked?: string[]) => {
    const next = picked ?? v.paras
    setParas(next)
    remount()
    addVersion(next, '版本恢复', `恢复自 ${v.id}`)
    setSavedAt('今天 ' + clock())
  }

  /** 采纳:把所选段落写入章节,事实进入待确认,被拒绝的推断单独记录 */
  const commitAdoption = (rv: any, acceptedParas: string[], acceptedFacts: any[], rejectedFacts: any[]) => {
    const [s, e] = rv.scope
    const before = paras
    const next = rv.mode === 'insert'
      ? [...paras.slice(0, e + 1), ...acceptedParas, ...paras.slice(e + 1)]
      : [...paras.slice(0, s), ...acceptedParas, ...paras.slice(e + 1)]
    setParas(next)
    remount()
    const v = addVersion(next, 'AI 采纳', rv.versionName)
    const newFacts = acceptedFacts.map((f) => ({ id: f.id, text: f.text, chapter: 12, status: 'pending', source: `第 12 章 · ${v.id}` }))
    setFacts((fs) => [...fs, ...newFacts])
    setRejected((r) => [...r, ...rejectedFacts.map((f) => ({ id: f.id, text: f.text }))])
    setLastCommit({ before, factIds: newFacts.map((f) => f.id), rejectedIds: rejectedFacts.map((f) => f.id), versionId: v.id })
    setChapterStatus('草稿 · 待定稿')
    setSavedAt('今天 ' + clock())
    setReview(null)
    showToast(`已写入第 12 章(${v.id}),${newFacts.length} 条事实待确认`, true)
    open('finalize', true)
  }

  const undoCommit = () => {
    if (!lastCommit) return
    const { before, factIds, rejectedIds, versionId } = lastCommit
    setParas(before)
    remount()
    addVersion(before, '撤销采纳', `反向修订,撤销 ${versionId}`)
    setFacts((fs) => fs.filter((f) => !factIds.includes(f.id)))
    setRejected((r) => r.filter((x) => !rejectedIds.includes(x.id)))
    setLastCommit(null)
    setToast(null)
    showToast('已撤销,旧记录保留在版本历史')
  }

  const value = {
    page, go, module: moduleOf(page), book, setBook, books, setBooks, paras, setParas, editorKey, remount, chapterStatus, setChapterStatus,
    versions, addVersion, saveManual, restoreVersion, sel, setSel, messages, setMessages, draft, setDraft, generating, setGenerating,
    review, setReview, facts, setFacts, rejected, lastCommit, commitAdoption, undoCommit, providers, setProviders, prefs, setPrefs,
    observer, setObserver, viewChapter, setViewChapter, person, setPerson, saveState, setSaveState, savedAt, setSavedAt,
    toast, showToast, setToast, ui, open, close, budget, setBudget, edges, setEdges, graphF, setGraphF, lib, setLib, cards, setCards,
  }
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

export type { Candidate }
