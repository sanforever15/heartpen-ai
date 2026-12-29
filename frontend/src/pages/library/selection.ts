const refs = new Map<string, string[]>()
export function noteRefs(book: string) { return refs.get(book) || [] }
export function setNoteRefs(book: string, ids: string[]) { refs.set(book, ids) }

type Review = {
  book: string, entry: string, source: string, revision: string, run: string
  kind: string, python: boolean, chapter: number, filter: string
  titles: Record<number,string>, reviewed: Set<number>, saved: Set<number>, dirty: Set<number>
}
export type Resume = {token:string, filter?:string}
export const selection = {book: '', entry: '', source: '', resume: undefined as Resume | undefined, review: undefined as Review | undefined}
export const kinds = ['节奏','冲突','人物入场','视角','伏笔']
export const blank = {title: '', author: '', edition: '', origin: '本地书单', star: true}
export const grant = {holder: '', basis: '', local: false, destination: '', sendChapter: false, expires: '', training: false, export: false}
type ReviewSummary = {token:string, chapter:number, updated:string, reviewed:number, saved:number, failed:number|null}
export type Source = { id: string, name: string, grant: typeof grant, available: boolean, revoked: string, chapters: string[], revision: string, notes: number, reviews: Record<string,ReviewSummary> }
export type Entry = typeof blank & {id: string, sources: Source[], cachedAt?:string, sourceCount:number, availableCount:number, reviewCount:number}
