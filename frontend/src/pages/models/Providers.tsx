import { useState } from 'react'
import { Cloud, Cpu, Plus } from 'lucide-react'
import { api } from '../../desktop'
import { useApp } from '../../store'
import { Badge, Confirm, Empty, Modal, PageHead, Toggle } from '../../ui'
import { useModels } from './useModels'
import { TaskModels } from './TaskModels'

const channels = {
  openai: ['OpenAI', 'https://api.openai.com/v1'],
  claude: ['Claude', 'https://api.anthropic.com/v1'],
  compat: ['OpenAI 兼容服务', ''],
  local: ['本地兼容服务', 'http://127.0.0.1:11434/v1'],
  codex: ['Codex CLI · OpenAI 云端', 'https://api.openai.com/v1'],
}
export function DesktopProviders() {
  const { page, go, prefs, showToast } = useApp()
  const { list, defaults, usable, load } = useModels()
  const [edit, setEdit] = useState<any>()
  const [key, setKey] = useState('')
  const [busy, setBusy] = useState(false)
  const [test, setTest] = useState<any>()
  const [models, setModels] = useState<string[]>([])
  const [error, setError] = useState('')
  function changeModel(model:string) {
    if(model!==edit.model)setEdit({...edit,model,input:null,output:null,window:0})
  }
  function configure(p?: any) {
    setModels([])
    setError('')
    setKey('')
    setEdit(p)
  }
  async function save(request: () => Promise<any>, text: string) {
    setBusy(true)
    setError('')
    try {
      await request()
      configure()
      showToast(text)
      window.dispatchEvent(new Event('providers-changed'))
    } catch (e) { setError(String(e)) }
    finally { setBusy(false); load() }
  }
  const warning = error && <p role="alert" className="callout bad mt-sm">{error}</p>
  if (page === 'P03') return <TaskModels {...{go,warning,list,defaults,busy,save,usable}} />
  return <>
    <PageHead title="厂商与连接" desc="每条连接对应一个模型。服务异常时不会自动改用其他厂商。" actions={<button className="btn primary" onClick={() => configure({ name: '', model: '', channel: 'openai', url: channels.openai[1], enabled: true, currency: 'USD' })}><Plus size={14} />添加连接</button>} />
    {prefs.offline && <p className="callout warn">纯离线模式下只允许本机回环地址。请确认本地服务不会转发数据。</p>}
    {!edit && warning}
    {!list.length && <Empty title="尚未配置模型" desc="可以先离线写作，需要 AI 协助时再添加连接。" />}
    <div className="grid g2 mt">{list.map(p => <section key={p.id} className="card" style={{ overflowWrap: 'anywhere' }}>
      <div className="row sp">
        <div className="row gap"><span className="seal" style={{ background: p.channel === 'local' ? 'var(--jade)' : 'var(--slate)' }}>{p.channel === 'local' ? <Cpu size={16} /> : <Cloud size={16} />}</span>
          <div><h4>{p.name}</h4><div className="sm muted">{channels[p.channel][0]} · {p.model}</div></div>
        </div>
        <Badge tone={usable.includes(p) && p.tested ? 'green' : 'gray'}>{!p.enabled ? '已禁用' : !usable.includes(p) ? '离线停用' : p.tested ? (p.channel === 'codex' ? '文本生成已验证' : '流式文本已验证') : '待验证'}</Badge>
      </div>
      <p className="sm mt">{p.url}</p>
      {p.testTime&&<p className="sm muted">{p.testTime} · {p.testMillis} 毫秒 · {p.tested?(p.usageVerified?'文本与用量回执均已验证':'已返回文本，未验证用量回执'):'连接检测失败'}</p>}
      <p className="sm muted">{p.hasKey ? '密钥已保存在系统凭据库' : '未使用密钥'}</p>
      {p.channel!=='codex' && <p className="sm muted">{p.structuredTime ? p.structuredTime + (p.structured?' · JSON 样例通过':' · JSON 样例未通过') : '结构化输出待检测'}</p>}
      <div className="row sp mt wrap"><div className="row gap wrap">
        <button className="btn sm" disabled={busy || !usable.includes(p)} onClick={() => setTest(p)}>检测连接</button>
        {p.channel!=='codex' && <>
          <button className="btn sm" disabled={busy || !usable.includes(p)} onClick={()=>setTest({...p,probe:true})}>检测 JSON</button>
          <button className="btn sm" disabled={busy || !usable.includes(p)} onClick={async()=>{
            setBusy(true)
            try {
              const names=await api.ListProviderModels(p.id)
              configure(p); setModels(names)
            } catch(e){setError(String(e))} finally {setBusy(false)}
          }}>查询模型列表</button>
        </>}
        <button className="btn sm" disabled={busy} onClick={() => configure(p)}>配置</button>
        <button className="btn sm" onClick={() => go('P03')}>分配任务</button></div>
        <Toggle label={'启用' + p.name} on={p.enabled} disabled={busy} onChange={v => save(() => api.DisableProvider(p.id, !v), v ? '已启用' : '已禁用')} />
      </div>
    </section>)}</div>
    {busy && !edit && <p role="status" className="muted mt">正在处理…</p>}
    {test && <Confirm title={test.probe?'检测结构化输出':'检测文本生成'} danger={false} body={<>{test.url} · {test.model} 将收到{test.probe?'布尔字段 ok 的 JSON 格式约束和固定指令“请只返回 JSON 对象，字段 ok 为布尔值 true。”':'固定短句“请只回复 OK”'}，输出上限 32 tokens。此次测试可能收费，不包含正文。</>} confirmText="确认检测" onClose={() => setTest(null)} onConfirm={() => test.probe?save(()=>api.TestStructuredOutput(test.id),'JSON 样例通过'):save(() => api.TestProvider(test.id), '连接成功，模型已返回文本')} />}
    {edit && <Modal title={edit.id ? '配置连接' : '添加模型连接'} onClose={() => configure()} footer={<><button className="btn" onClick={() => configure()}>取消</button><button className="btn primary" disabled={busy || !edit.model.trim() || !edit.url.trim()} onClick={() => save(() => api.SaveProvider(edit, key), '已保存，可单独检测连接')}>保存连接</button></>}>
      {!edit.id && <div className="row gap">
        <button className="btn sm" disabled={busy} onClick={() => configure({ name: '本地千问 0.5B', channel: 'local', model: 'heartpen-qwen', url: 'http://127.0.0.1:18521/v1', currency: 'CNY', input: 0, output: 0, enabled: true })}><Cpu size={14} />填入本地千问</button>
        <span className="sm muted">先运行程序目录的“start-local-model.ps1”，无需密钥。</span>
      </div>}
      <label className="label">通道<select className="select" value={edit.channel} disabled={!!edit.id} onChange={e => {
        const channel = e.target.value
        setKey('')
        setEdit({ name: '', channel, url: channels[channel][1], model: '', enabled: true, currency: edit.currency })
      }}>{Object.entries(channels).map(([id, [name]]) => <option key={id} value={id}>{name}</option>)}</select></label>
      {edit.channel === 'codex' && <>
        <p className="callout warn sm">仅支持已核验的 Windows x64 0.163.0 或 0.180.0-alpha.5.1 版 codex.exe。CLI 在临时目录只读运行，需独立 API 密钥，会联网并可能收费。纯离线或硬预算下禁用。</p>
        <button className="btn sm mt-sm" disabled={busy} onClick={async () => {
          setBusy(true)
          setError('')
          try {
            const cli = await api.PickCodex()
            if (cli) setEdit(p => p && { ...p, cli })
          } catch (e) { setError(String(e)) }
          finally { setBusy(false) }
        }}>选择并核验 codex.exe</button>
        <p className="sm muted" style={{ overflowWrap: 'anywhere' }}>{edit.cli || '尚未选择'}</p>
      </>}
      <label className="label">接口根地址<input className="input" value={edit.url} readOnly={['claude', 'openai', 'codex'].includes(edit.channel)} onChange={e => setEdit({ ...edit, url: e.target.value })} placeholder="https://api.example.com/v1" /></label>
      <label className="label">上下文窗口（含输出，词元）<input className="input" type="number" min="1024" max="2000000" placeholder={edit.model==='heartpen-qwen'?'8192':'请参照模型规格填写'} value={edit.window||''} onChange={e=>setEdit({...edit,window:Number(e.target.value)})}/></label>
      <div className="grid g2">
        <label className="label">连接名称<input className="input" value={edit.name} onChange={e => setEdit({ ...edit, name: e.target.value })} placeholder="默认使用模型名" /></label>
        <label className="label">模型 ID<input className="input" value={edit.model} onChange={e => changeModel(e.target.value)} /></label>
      </div>
      <label className="label">API 密钥<input className="input" type="password" autoComplete="off" value={key} onChange={e => setKey(e.target.value)} placeholder={edit.hasKey ? '保留原密钥。更换地址时请重新输入' : '保存在 Windows 凭据管理器'} /></label>
      <div className="grid g3"><label className="label">币种<select className="select" value={edit.currency} onChange={e => setEdit({ ...edit, currency: e.target.value })}><option>USD</option><option>CNY</option></select></label>
        {['input', 'output'].map((field, i) => <label className="label" key={field}>{i ? '输出' : '输入'}单价 / 百万 tokens<input className="input" type="number" min="0" value={edit[field] ?? ''} placeholder="未知" onChange={e => setEdit({ ...edit, [field]: e.target.value === '' ? null : Number(e.target.value) })} /></label>)}
      </div>
      {!!models.length && <label className="label">本次目录返回 {models.length} 个模型，选择后核对单价及窗口
        <select className="select" value={models.includes(edit.model)?edit.model:''} onChange={e=>changeModel(e.target.value)}>
          <option disabled value="">选择模型或手动填写</option>
          {models.map(m=><option key={m} value={m}>{m}</option>)}
        </select>
      </label>}
      <p className="muted sm mt">保存不会发送请求。目录中的模型需单独检测实际能力，只有返回用量的服务才能自动结算。</p>
      {warning}
    </Modal>}
  </>
}
