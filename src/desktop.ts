export const api = (globalThis as any).go?.main?.App
export type Block = {id:string, text:string}
export function editBlocks(old:Block[], value:string) {
  const lines=value.split('\n')
  let left=0, end=lines.length, last=old.length
  while(left<end && old[left]?.text===lines[left]) left++
  while(end>left && last>left && old[last-1].text===lines[end-1]) { end--; last-- }
  return lines.map((text,i)=>({
    id: i>=end ? old[last+i-end].id : i<last ? old[i].id : crypto.randomUUID(), text
  }))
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
