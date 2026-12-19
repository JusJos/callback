import { useEffect, useRef, useState, type ReactNode } from 'react'
import { cx, statusWord } from '../lib'

// ---- icons (1.6px strokes)

const paths = {
  plus: 'M12 5v14M5 12h14',
  gear: 'M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7Zm7.4-2.1.9 1.6-1.8 3.1-1.8-.3a7.6 7.6 0 0 1-1.7 1l-.6 1.7H10.6l-.6-1.7a7.6 7.6 0 0 1-1.7-1l-1.8.3L4.7 15l.9-1.6a7.4 7.4 0 0 1 0-2l-.9-1.6 1.8-3.1 1.8.3a7.6 7.6 0 0 1 1.7-1l.6-1.7h3.8l.6 1.7a7.6 7.6 0 0 1 1.7 1l1.8-.3 1.8 3.1-.9 1.6a7.4 7.4 0 0 1 0 2Z',
  search: 'm20 20-4.2-4.2M11 18a7 7 0 1 1 0-14 7 7 0 0 1 0 14Z',
  back: 'M15 18l-6-6 6-6',
  close: 'M6 6l12 12M18 6 6 18',
  out: 'M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5',
  download: 'M12 4v11m0 0-4-4m4 4 4-4M5 19h14',
  copy: 'M9 9h10v10H9zM5 15V5h10',
  cal: 'M5 6h14v14H5zM5 10h14M9 3v4M15 3v4',
}
export type IconName = keyof typeof paths
export function Icon({ name, label }: { name: IconName; label?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden={label ? undefined : true} role={label ? 'img' : undefined} aria-label={label}>
      <path d={paths[name]} />
    </svg>
  )
}

// ---- company logo, or its first letter on a tint picked from the name

const tints = ['#eceffd', '#e6f5ec', '#fff0e8', '#fdf4d6', '#f3eefc', '#e8f4f8', '#fbeaf0']
export function Logo({ name, src, big }: { name: string; src?: string; big?: boolean }) {
  const [broken, setBroken] = useState(false)
  if (src && !broken) {
    return (
      <span className={cx('logo', big && 'big')}>
        <img src={src} alt="" loading="lazy" onError={() => setBroken(true)} />
      </span>
    )
  }
  let h = 0
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0
  const letter = (name.match(/[A-Za-z0-9]/)?.[0] ?? '?').toUpperCase()
  return (
    <span className={cx('logo letter', big && 'big')} ref={(el) => el?.style.setProperty('background', tints[h % tints.length])} aria-hidden="true">
      {letter}
    </span>
  )
}

export function StatusPill({ status, ghosted }: { status: string; ghosted?: boolean }) {
  const s = ghosted && status === 'applied' ? 'ghosted' : status
  return (
    <span className={cx('pill', 's-' + s)}>
      <i aria-hidden="true" />
      {statusWord[s] ?? s}
    </span>
  )
}

// ---- a sheet that slides up on phones, a dialog on wide screens

export function Sheet({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    document.addEventListener('keydown', key)
    document.body.style.overflow = 'hidden'
    ref.current?.querySelector<HTMLElement>('input, select, textarea, button:not(.iconbtn)')?.focus()
    return () => {
      document.removeEventListener('keydown', key)
      document.body.style.overflow = ''
      prev?.focus()
    }
  }, [onClose])
  return (
    <div className="backdrop" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="sheet" role="dialog" aria-modal="true" aria-label={title} ref={ref}>
        <div className="sheet-head">
          <h2>{title}</h2>
          <button className="iconbtn" onClick={onClose} aria-label="Close">
            <Icon name="close" />
          </button>
        </div>
        {children}
      </div>
    </div>
  )
}

export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="field">
      <span>{label}</span>
      {children}
    </label>
  )
}

export function Err({ text }: { text: string | null | undefined }) {
  return text ? (
    <p className="error" role="alert">
      {text}
    </p>
  ) : null
}

// ---- one tooltip for every chart: value first, then the name, keyed with a short line

export interface TipRow {
  value: string
  label: string
  color?: string
}
export interface TipState {
  x: number
  y: number
  title: string
  rows: TipRow[]
}

export function Tip({ tip }: { tip: TipState | null }) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = ref.current
    if (!el || !tip) return
    const w = el.offsetWidth
    const h = el.offsetHeight
    const left = Math.min(Math.max(8, tip.x - w / 2), window.innerWidth - w - 8)
    const top = tip.y - h - 12 < 8 ? tip.y + 16 : tip.y - h - 12
    el.style.left = left + 'px'
    el.style.top = top + 'px'
  }, [tip])
  if (!tip) return null
  return (
    <div className="tip" ref={ref} role="status">
      <div className="t-title">{tip.title}</div>
      {tip.rows.map((r) => (
        <div className="t-row" key={r.label}>
          {r.color && <i className="key" ref={(el) => el?.style.setProperty('background', r.color!)} />}
          <b>{r.value}</b>
          <span>{r.label}</span>
        </div>
      ))}
    </div>
  )
}
