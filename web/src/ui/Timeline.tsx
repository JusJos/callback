import { useLayoutEffect, useRef, useState } from 'react'
import { statusWord, toDate, tz } from '../lib'
import type { MailItem } from '../types'
import { Logo, StatusPill } from './bits'

// The day a mail came, in words: Today, Yesterday, Mon 15 Dec.
function dayName(at: string): string {
  const key = (d: Date) => d.toLocaleDateString('en-CA', { timeZone: tz })
  const d = toDate(at)
  const today = new Date()
  const yesterday = new Date(today.getTime() - 86400000)
  if (key(d) === key(today)) return 'Today'
  if (key(d) === key(yesterday)) return 'Yesterday'
  const sameYear = d.getFullYear() === today.getFullYear()
  return d.toLocaleDateString('en-IN', { weekday: 'short', day: 'numeric', month: 'short', ...(sameYear ? {} : { year: 'numeric' }), timeZone: tz })
}

const time = (at: string) => toDate(at).toLocaleTimeString('en-IN', { hour: 'numeric', minute: '2-digit', timeZone: tz })

const legend = ['applied', 'assessment', 'interview', 'offer', 'rejected', 'update']

/**
 * The mails as a road: rows that run one way and then the other, joined by rounded turns, a stop for each mail
 * and a day marker where a new day starts. One stop a row on a phone, three on a wide screen.
 */
export function Snake({ items, onOpen }: { items: MailItem[]; onOpen: (id: string) => void }) {
  const box = useRef<HTMLDivElement>(null)
  const [cols, setCols] = useState(1)
  const [road, setRoad] = useState('')
  const [size, setSize] = useState({ w: 0, h: 0 })

  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const draw = () => {
      const w = el.clientWidth
      const n = w >= 860 ? 3 : w >= 540 ? 2 : 1
      setCols(n)
      const top = el.getBoundingClientRect()
      const ys: { y: number; xs: number[] }[] = []
      el.querySelectorAll<HTMLElement>('[data-row]').forEach((row) => {
        const dots = Array.from(row.querySelectorAll<HTMLElement>('.sdot')).map((d) => d.getBoundingClientRect())
        if (dots.length === 0) return
        ys.push({ y: dots[0].top + dots[0].height / 2 - top.top, xs: dots.map((d) => d.left + d.width / 2 - top.left) })
      })
      if (ys.length === 0) return setRoad('')
      const L = 8
      const R = w - 8
      let d = `M ${ys.length === 1 && n === 1 ? L : L} ${ys[0].y}`
      ys.forEach((row, i) => {
        const next = ys[i + 1]
        const right = i % 2 === 0 // even rows run left to right
        if (!next) {
          const end = right ? Math.max(...row.xs) : Math.min(...row.xs)
          d += ` H ${end}`
          return
        }
        const r = Math.max(6, Math.min(26, (next.y - row.y) / 2))
        if (right) d += ` H ${R - r} A ${r} ${r} 0 0 1 ${R} ${row.y + r} V ${next.y - r} A ${r} ${r} 0 0 1 ${R - r} ${next.y}`
        else d += ` H ${L + r} A ${r} ${r} 0 0 0 ${L} ${row.y + r} V ${next.y - r} A ${r} ${r} 0 0 0 ${L + r} ${next.y}`
      })
      setRoad(d)
      setSize({ w, h: el.scrollHeight })
    }
    draw()
    const ro = new ResizeObserver(draw)
    ro.observe(el)
    return () => ro.disconnect()
  }, [items, cols])

  const rows: MailItem[][] = []
  for (let i = 0; i < items.length; i += cols) rows.push(items.slice(i, i + cols))
  let lastDay = ''

  return (
    <div className="snake" ref={box}>
      <svg className="road" width={size.w} height={size.h} aria-hidden="true">
        <path d={road} />
      </svg>
      {rows.map((row, r) => (
        <div className="srow" data-row key={r} style={{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` }}>
          {row.map((m, i) => {
            const dn = dayName(m.at)
            const newDay = dn !== lastDay
            lastDay = dn
            const col = r % 2 === 0 ? i + 1 : cols - i // odd rows run right to left
            return (
              <div className="scell" key={m.id} style={{ gridColumn: col, gridRow: 1 }}>
                <div className="shead">
                  {newDay && (
                    <span className="sday">
                      <i aria-hidden="true">//</i>
                      {dn}
                    </span>
                  )}
                  <span className={'sdot d-' + (m.status || 'update')} title={statusWord[m.status] ?? ''} />
                </div>
                <article className="scard">
                  <button className="scard-main" onClick={() => onOpen(m.id)} aria-label={`${m.headline}. Read the summary and mail`}>
                    <div className="scard-top">
                      <Logo name={m.company || m.sender} src={m.logo} />
                      <span className="scard-who">
                        <b>{m.company || 'Company not known'}</b>
                        {m.role && <span>{m.role}</span>}
                      </span>
                      <span className="mono">{time(m.at)}</span>
                    </div>
                    <div className="scard-head">{m.headline}</div>
                    {m.gist && <p className="scard-gist">{m.gist}</p>}
                  </button>
                  <div className="scard-foot">
                    <StatusPill status={m.status || 'update'} />
                    <button className="link" onClick={() => onOpen(m.id)}>
                      Read mail
                    </button>
                  </div>
                </article>
              </div>
            )
          })}
        </div>
      ))}
    </div>
  )
}

export function Legend() {
  return (
    <div className="legend" aria-label="What the colours mean">
      <span className="mono">Stops</span>
      {legend.map((s) => (
        <span key={s} className="legend-item">
          <span className={'sdot small d-' + s} />
          {statusWord[s]}
        </span>
      ))}
    </div>
  )
}
