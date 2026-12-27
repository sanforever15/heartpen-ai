import assert from 'node:assert/strict'
import { editBlocks, writer } from './src/desktop.ts'
const seed = [{id:'a',text:'风'}, {id:'b',text:'雨'}]
const old=[{id:'a',text:'甲'},{id:'b',text:'乙'},{id:'c',text:'丙'}]
const bulk=editBlocks(old,'序\n甲\n乙改\n丙')
assert.deepEqual(bulk.slice(1).map(b=>b.id),['a','b','c'])
assert.deepEqual(editBlocks(old,'乙\n甲\n丙').map(b=>b.id),['b','a','c'])
const ambiguous=editBlocks(old,'新一\n新二\n丙')
assert.ok(!ambiguous.some(b=>['a','b'].includes(b.id)))
const repeated=editBlocks(old,'序\n甲\n甲\n乙改\n丙')
assert.equal(new Set(repeated.map(b=>b.id)).size,repeated.length)
const next = editBlocks(seed,'风\n云\n雨')
assert.equal(next[2].id,'b')
assert.equal(editBlocks(next,'风\n云🌧\n雨')[1].id,next[1].id)
let resume, saved=[]
const wait=new Promise(ok=>resume=ok)
const draft=writer({blocks:seed,version:0},async (c, op)=>{
  saved.push(c)
  await wait
  return {...c,version:c.version+1}
},()=>{})
draft.edit('风\n云')
const a=draft.flush()
draft.edit('风\n云雨')
const b=draft.flush()
resume()
await Promise.all([a,b])
assert.deepEqual(saved.map(c=>c.version),[0,1])
assert.equal(saved[1].blocks[1].text,'云雨')
let first=true
const fail=writer({blocks:seed,version:0},async c=>{
  if(first){first=false;throw Error('写入失败')}
  return {...c,version:c.version+1}
},()=>{})
fail.edit('保留草稿')
await assert.rejects(fail.flush())
await fail.flush()
assert.equal(fail.current().blocks[0].text,'保留草稿')
assert.equal(fail.current().version,1)
const limit=writer({blocks:seed,version:0},async c=>{
  if(c.blocks[0].text.length>1)throw Error('INVALID_INPUT')
  return {...c,version:c.version+1}
},()=>{})
limit.edit('过长')
await assert.rejects(limit.flush())
limit.edit('短')
await limit.flush()
assert.equal(limit.current().version,1)
const manual=writer({blocks:seed,version:0},async c=>({...c,version:c.version+1}),()=>{})
const revision=manual.revise(async c=>({...c,version:c.version+1}))
manual.edit('保存期间追加')
await revision
await manual.flush()
assert.equal(manual.current().blocks[0].text,'保存期间追加')
assert.equal(manual.current().version,2)
console.log('段落定位、连续输入、保存失败重试通过')
