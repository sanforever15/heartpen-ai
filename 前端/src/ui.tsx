import { ReactNode, useEffect, useRef } from 'react'
import { X } from 'lucide-react'

function useOverlay(onClose: () => void) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null
    const el = ref.current
    const first = el?.querySelector<HTMLElement>('[data-autofocus], input, textarea, select, button:not(.icon-btn)')
    first?.focus()
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { e.stopPropagation(); onClose() }
    }
    document.addEventListener('keydown', key)
    return () => { document.removeEventListener('keydown', key); prev?.focus?.() }
  }, [])
  return ref
}

export function Modal({ title, onClose, children, footer, width = 560 }: { title: string; onClose: () => void; children: ReactNode; footer?: ReactNode; width?: number }) {
  const ref = useOverlay(onClose)
  return (
    <div className="scrim" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal" role="dialog" aria-modal="true" aria-label={title} style={{ width }} ref={ref}>
        <header className="modal-h"><h3>{title}</h3><button className="icon-btn" aria-label="关闭" onClick={onClose}><X size={16} /></button></header>
        <div className="modal-b">{children}</div>
        {footer && <footer className="modal-f">{footer}</footer>}
      </div>
    </div>
  )
}

export function Drawer({ title, sub, onClose, children, footer, width = 420 }: { title: string; sub?: string; onClose: () => void; children: ReactNode; footer?: ReactNode; width?: number }) {
  const ref = useOverlay(onClose)
  return (
    <div className="scrim drawer-scrim" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <aside className="drawer" role="dialog" aria-modal="true" aria-label={title} style={{ width }} ref={ref}>
        <header className="modal-h"><div><h3>{title}</h3>{sub && <p className="muted sm">{sub}</p>}</div><button className="icon-btn" aria-label="关闭" onClick={onClose}><X size={16} /></button></header>
        <div className="modal-b">{children}</div>
        {footer && <footer className="modal-f">{footer}</footer>}
      </aside>
    </div>
  )
}

export function Badge({ tone = 'gray', children }: { tone?: 'gray' | 'red' | 'green' | 'amber' | 'blue'; children: ReactNode }) {
  return <span className={`badge ${tone}`}>{children}</span>
}

export function Toggle({ on, onChange, label, disabled }: { on: boolean; onChange: (v: boolean) => void; label: string; disabled?: boolean }) {
  return (
    <button role="switch" aria-checked={on} aria-label={label} disabled={disabled} className={`toggle ${on ? 'on' : ''}`} onClick={() => onChange(!on)}><i /></button>
  )
}

export function Empty({ title, desc, action }: { title: string; desc?: string; action?: ReactNode }) {
  return (
    <div className="empty">
      <div className="seal">笔</div>
      <h4>{title}</h4>
      {desc && <p className="muted">{desc}</p>}
      {action}
    </div>
  )
}

export function PageHead({ code, title, desc, actions }: { code?: string; title: string; desc?: string; actions?: ReactNode }) {
  return (
    <div className="page-head">
      <div><h2>{title}</h2>{desc && <p className="muted">{desc}</p>}</div>
      <div className="row gap">{actions}</div>
    </div>
  )
}

export function Tabs({ items, value, onChange }: { items: [string, string][]; value: string; onChange: (v: string) => void }) {
  return (
    <div className="tabs" role="tablist">
      {items.map(([k, l]) => (
        <button key={k} role="tab" aria-selected={value === k} className={value === k ? 'on' : ''} onClick={() => onChange(k)}>{l}</button>
      ))}
    </div>
  )
}

export function Confirm({ title, body, confirmText, onConfirm, onClose, danger = true }: { title: string; body: ReactNode; confirmText: string; onConfirm: () => void; onClose: () => void; danger?: boolean }) {
  return (
    <Modal title={title} onClose={onClose} width={460}
      footer={<><button className="btn" data-autofocus onClick={onClose}>取消</button><button className={`btn ${danger ? 'danger' : 'primary'}`} onClick={() => { onConfirm(); onClose() }}>{confirmText}</button></>}>
      <div className="confirm-body">{body}</div>
    </Modal>
  )
}
