export const api = (globalThis as any).go?.main?.App
export type Block = {id:string, text:string}
export const hasVisibleText=(text:string)=>/[\p{L}\p{N}\p{P}\p{S}]/u.test(text)
export function instructionError(text:string) {
  const limit=64000
  if(text.length*3<=limit)return ''
  const excess=new TextEncoder().encode(text).length-limit
  return excess>0 ? `指令上限为 ${limit} 字节，超出 ${excess} 字节，请精简后重试。` : ''
}
export function editBlocks(old:Block[], value:string) {
  const lines=value.split('\n')
  let left=0, end=lines.length, last=old.length
  while(left<end && old[left]?.text===lines[left]) left++
  while(end>left && last>left && old[last-1].text===lines[end-1]) { end--; last-- }
  // 批量粘贴时先认出唯一的原段。只有相邻锚点间一对一的修改才沿用旧标识。
  const positions=new Map<string,number>()
  const seen=new Set<string>()
  for(let i=left;i<last;i++){
    const text=old[i].text
    positions.set(text,positions.has(text)?-1:i)
  }
  for(let i=left;i<end;i++){
    if(seen.has(lines[i]))positions.set(lines[i],-1)
    seen.add(lines[i])
  }
  const matches=lines.slice(left,end).map(text=>positions.get(text)??-1)
  const used=new Set(matches)
  return lines.map((text,i)=>{
    if(i<left)return old[i]
    if(i>=end)return old[last+i-end]
    const k=i-left
    let j=matches[k]
    if(j<0){
      const before=k===0?left-1:matches[k-1]
      const after=i+1===end?last:matches[k+1]
      if((k===0||before>=0)&&after===before+2&&!used.has(before+1))j=before+1
    }
    return {id:j<0?crypto.randomUUID():old[j].id,text}
  })
}

// 每章只保留一个在途请求。失败保留原操作号，确认后再送出最新输入。
export function writer(initial:any, save:(c:any,op:string)=>Promise<any>, change:(state:string,c:any,error?:unknown)=>void) {
  let chapter=initial, dirty=false, pending:any, flight:Promise<void>|undefined
  let timer:number, first=0
  async function drain(){
    while (dirty || pending) {
      clearTimeout(timer)
      if(!pending) {
        pending={chapter,op:crypto.randomUUID(),write:save}
        dirty=false
        first=0
      }
      change('saving',chapter)
      try {
        const result=await pending.write(pending.chapter,pending.op)
        pending=undefined
        chapter=dirty ? {...result,blocks:chapter.blocks} : result
      } catch(e) {
        if (String(e).includes('INVALID_INPUT')) {
          pending=undefined
          dirty=true
        }
        change('failed',chapter,e)
        throw e
      }
    }
    change('saved',chapter)
  }
  async function revise(write:typeof save) {
    if(flight || pending)await flush()
    pending={chapter,op:crypto.randomUUID(),write}
    dirty=false
    first=0
    await flush()
  }
  function flush(){
    if (!flight && (dirty||pending)) flight=drain().finally(()=>{flight=undefined})
    return flight ?? Promise.resolve()
  }
  function edit(text:string) {
    chapter={...chapter,blocks:editBlocks(chapter.blocks,text)}
    dirty=true
    change('typing',chapter)
    first ||= Date.now()
    clearTimeout(timer)
    timer=setTimeout(()=>flush().catch(()=>{}), Math.min(1000,first+10000-Date.now()))
  }
  return {edit,flush,revise,current:()=>chapter,stop:()=>clearTimeout(timer)}
}
