import { useEffect, useMemo, useRef, useState } from 'react'
import { day, pct } from '../lib'
import type { Group } from '../types'
import { Tip, type TipState } from './bits'

// Chart colours: brand blue and orange, checked with the dataviz validator (contrast and colour-blind separation).
export const BLUE = '#2f45e0'
export const ORANGE = '#ff5610'

function groupTip(g: Group, x: number, y: number): TipState {
  return {
    x,
    y,
    title: g.name,
    rows: [
      { value: String(g.applied), label: 'applied' },
      { value: String(g.heard_back), label: 'heard back' },
      { value: String(g.interviews), label: 'got an interview' },
      { value: String(g.offers), label: g.offers === 1 ? 'offer' : 'offers' },
      { value: String(g.rejected), label: 'rejected' },
      { value: pct(g.response_rate), label: 'reply rate' },
    ],
  }
}

/** Ranked bars, one hue, the count at each bar's end. Hover or focus a row for the rest; the table has it all. */
export function BarList({ groups, label, max: cap = 8 }: { groups: Group[]; label: string; max?: number }) {
  const [tip, setTip] = useState<TipState | null>(null)
  const shown = groups.slice(0, cap)
  const top = Math.max(1, ...shown.map((g) => g.applied))
  return (
    <>
      <ul className="barlist" aria-label={label} onMouseLeave={() => setTip(null)}>
        {shown.map((g) => {
          const show = (el: HTMLElement) => {
            const r = el.querySelector('.bar')!.getBoundingClientRect()
            setTip(groupTip(g, r.right, r.top))
          }
          return (
            <li
              key={g.name}
              tabIndex={0}
              aria-label={`${g.name}: ${g.applied} applied, ${g.heard_back} heard back, ${pct(g.response_rate)} reply rate`}
              onMouseMove={(e) => show(e.currentTarget)}
              onFocus={(e) => show(e.currentTarget)}
              onBlur={() => setTip(null)}
            >
              <span className="name">{g.name}</span>
              <span className="track">
                <span className="bar" style={{ width: `calc((100% - 40px) * ${g.applied / top})` }} />
                <span className="val">{g.applied}</span>
              </span>
            </li>
          )
        })}
      </ul>
      {groups.length > cap && <p className="faint" style={{ fontSize: 13, margin: '8px 0 0' }}>And {groups.length - cap} more in the table.</p>}
      <Tip tip={tip} />
    </>
  )
}

export function GroupTable({ groups, first }: { groups: Group[]; first: string }) {
  return (
    <div className="table-wrap">
      <table className="data">
        <thead>
          <tr>
            <th scope="col">{first}</th>
            <th scope="col">Applied</th>
            <th scope="col">Heard back</th>
            <th scope="col">Interview</th>
            <th scope="col">Offer</th>
            <th scope="col">Rejected</th>
            <th scope="col">Reply rate</th>
          </tr>
        </thead>
        <tbody>
          {groups.map((g) => (
            <tr key={g.name}>
              <th scope="row">{g.name}</th>
              <td>{g.applied}</td>
              <td>{g.heard_back}</td>
              <td>{g.interviews}</td>
              <td>{g.offers}</td>
              <td>{g.rejected}</td>
              <td>{pct(g.response_rate)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function niceMax(v: number): number {
  if (v <= 4) return 4
  const step = Math.pow(10, Math.floor(Math.log10(v)))
  for (const m of [1, 2, 2.5, 5, 10]) if (m * step >= v) return m * step
  return 10 * step
}

export interface Series {
  name: string
  color: string
  values: number[]
}

/** Lines over weeks on one axis. A crosshair snaps to the nearest week and the tooltip lists every series there. */
export function LineChart({ weeks, series, label }: { weeks: string[]; series: Series[]; label: string }) {
  // drawn at the card's own width, so text stays its real size on any screen
  const box = useRef<HTMLDivElement>(null)
  const [W, setW] = useState(640)
  useEffect(() => {
    const el = box.current
    if (!el) return
    const ro = new ResizeObserver(([e]) => setW(Math.max(280, Math.round(e.contentRect.width))))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  const H = W < 500 ? 200 : 240
  const pad = { l: 34, r: 74, t: 12, b: 26 }
  const iw = W - pad.l - pad.r
  const ih = H - pad.t - pad.b
  const top = niceMax(Math.max(1, ...series.flatMap((s) => s.values)))
  const ticks = [0, top / 4, top / 2, (3 * top) / 4, top].filter((t) => Number.isInteger(t))
  const x = (i: number) => pad.l + (weeks.length === 1 ? iw / 2 : (i * iw) / (weeks.length - 1))
  const y = (v: number) => pad.t + ih - (v / top) * ih
  const [at, setAt] = useState<number | null>(null)
  const [tip, setTip] = useState<TipState | null>(null)
  const svg = useRef<SVGSVGElement>(null)

  const paths = useMemo(
    () => series.map((s) => s.values.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join(' ')),
    [series, weeks.length, top, W, H],
  )

  const showAt = (i: number) => {
    setAt(i)
    const r = svg.current!.getBoundingClientRect()
    const scale = r.width / W
    setTip({
      x: r.left + x(i) * scale,
      y: r.top + y(Math.max(...series.map((s) => s.values[i]))) * scale,
      title: 'Week of ' + day(weeks[i]),
      rows: series.map((s) => ({ value: String(s.values[i]), label: s.name.toLowerCase(), color: s.color })),
    })
  }
  const move = (clientX: number) => {
    const r = svg.current!.getBoundingClientRect()
    const px = ((clientX - r.left) / r.width) * W
    const i = Math.round(((px - pad.l) / iw) * (weeks.length - 1))
    showAt(Math.max(0, Math.min(weeks.length - 1, i)))
  }
  const hide = () => {
    setAt(null)
    setTip(null)
  }

  // end labels only where the two ends sit apart; the legend names them anyway
  const last = weeks.length - 1
  const ends = series.map((s) => ({ s, y: y(s.values[last]) }))
  const apart = ends.length < 2 || Math.abs(ends[0].y - ends[1].y) >= 16
  const xLabels = [0, Math.floor(last / 2), last].filter((v, i, a) => a.indexOf(v) === i)

  return (
    <div ref={box} className="chart-box">
      <div className="legend">
        {series.map((s) => (
          <span key={s.name}>
            <i style={{ background: s.color }} />
            {s.name}
          </span>
        ))}
      </div>
      <svg
        ref={svg}
        className="linechart"
        viewBox={`0 0 ${W} ${H}`}
        role="img"
        aria-label={label}
        tabIndex={0}
        onPointerMove={(e) => move(e.clientX)}
        onPointerDown={(e) => move(e.clientX)}
        onPointerLeave={hide}
        onBlur={hide}
        onKeyDown={(e) => {
          if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
            e.preventDefault()
            const i = at === null ? last : Math.max(0, Math.min(last, at + (e.key === 'ArrowRight' ? 1 : -1)))
            showAt(i)
          }
        }}
      >
        <g className="grid">
          {ticks.map((t) => (
            <line key={t} x1={pad.l} x2={W - pad.r} y1={y(t)} y2={y(t)} />
          ))}
        </g>
        {ticks.map((t) => (
          <text key={t} x={pad.l - 8} y={y(t) + 4} textAnchor="end">
            {t}
          </text>
        ))}
        <g className="axis">
          <line x1={pad.l} x2={W - pad.r} y1={y(0)} y2={y(0)} />
        </g>
        {xLabels.map((i) => (
          <text key={i} x={x(i)} y={H - 6} textAnchor={i === 0 ? 'start' : i === last ? 'end' : 'middle'}>
            {day(weeks[i])}
          </text>
        ))}
        {at !== null && <line className="cross" x1={x(at)} x2={x(at)} y1={pad.t} y2={y(0)} />}
        {series.map((s, k) => (
          <path key={s.name} className="series" d={paths[k]} stroke={s.color} />
        ))}
        {series.map((s) => (
          <circle key={s.name} cx={x(last)} cy={y(s.values[last])} r={4} fill={s.color} stroke="#fff" strokeWidth={2} />
        ))}
        {at !== null &&
          series.map((s) => <circle key={'h' + s.name} cx={x(at)} cy={y(s.values[at])} r={4.5} fill={s.color} stroke="#fff" strokeWidth={2} />)}
        {apart &&
          ends.map((e) => (
            <text key={e.s.name} x={x(last) + 10} y={e.y + 4}>
              {e.s.values[last]} {e.s.name.toLowerCase()}
            </text>
          ))}
      </svg>
      <Tip tip={tip} />
    </div>
  )
}
