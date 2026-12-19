import { useState } from 'react'
import { useData } from '../api'
import { pct, plural } from '../lib'
import type { Dashboard, Group, Stats as StatsT } from '../types'
import { Err } from './bits'
import { BLUE, BarList, GroupTable, LineChart, ORANGE } from './Charts'

const ranges = [
  { weeks: 8, label: '8 weeks' },
  { weeks: 26, label: '6 months' },
  { weeks: 52, label: '1 year' },
  { weeks: 0, label: 'All time' },
]

function days(v: number) {
  if (v < 0) return '—'
  return v < 1 ? '< 1' : String(Math.round(v))
}

const sizes = ['1–50', '51–200', '201–1k', '1k–10k', '10k+']
/** Sizes have an order of their own: small to large, unknown last. */
function bySize(g: Group[]): Group[] {
  const at = (n: string) => (sizes.includes(n) ? sizes.indexOf(n) : sizes.length)
  return [...g].sort((a, b) => at(a.name) - at(b.name))
}

function Breakdown({ title, note, groups, first, ordered }: { title: string; note: string; groups: Group[]; first: string; ordered?: boolean }) {
  const [table, setTable] = useState(false)
  return (
    <section className="card">
      <div className="chart-head">
        <div>
          <h3>{title}</h3>
          <p>{note}</p>
        </div>
        <div className="seg" role="group" aria-label={`${title}: show as`}>
          <button aria-pressed={!table} onClick={() => setTable(false)}>
            Chart
          </button>
          <button aria-pressed={table} onClick={() => setTable(true)}>
            Table
          </button>
        </div>
      </div>
      {groups.length === 0 ? (
        <p className="empty">Nothing in this range.</p>
      ) : table ? (
        <GroupTable groups={groups} first={first} />
      ) : (
        <BarList groups={groups} label={title} max={ordered ? 12 : 8} />
      )}
    </section>
  )
}

export function Stats() {
  const [weeks, setWeeks] = useState(26)
  const { data: s, error, loading } = useData<StatsT>('/api/stats?weeks=' + weeks)
  const { data: d } = useData<Dashboard>('/api/dashboard')

  const heard = s ? s.by_source.reduce((n, g) => n + g.heard_back, 0) : 0
  const rate = s && s.total > 0 ? heard / s.total : 0
  const funnel: Group[] = (d?.funnel ?? []).map((f) => ({
    name: f.label,
    applied: f.count,
    heard_back: 0,
    interviews: 0,
    offers: 0,
    rejected: 0,
    response_rate: 0,
  }))

  return (
    <>
      <h1 className="display">Stats</h1>
      <div className="filters">
        <div className="seg" role="group" aria-label="Range">
          {ranges.map((r) => (
            <button key={r.weeks} aria-pressed={weeks === r.weeks} onClick={() => setWeeks(r.weeks)}>
              {r.label}
            </button>
          ))}
        </div>
      </div>
      <Err text={error} />
      {s && (
        <div className={loading ? 'stack spin' : 'stack'}>
          <div className="kpis">
            <div className="kpi">
              <div className="label">Applied</div>
              <div className="value">{s.total.toLocaleString('en-IN')}</div>
            </div>
            <div className="kpi">
              <div className="label">Heard back</div>
              <div className="value">{pct(rate)}</div>
            </div>
            <div className="kpi">
              <div className="label">Days to a first reply</div>
              <div className="value">
                {days(s.days_to_reply)} <small>median</small>
              </div>
            </div>
            <div className="kpi">
              <div className="label">Days to a rejection</div>
              <div className="value">
                {days(s.days_to_reject)} <small>median</small>
              </div>
            </div>
          </div>

          <section className="card">
            <div className="chart-head">
              <div>
                <h3>Every week</h3>
                <p>Applications sent, and first replies from companies</p>
              </div>
            </div>
            <LineChart
              label={`Applications and replies per week, ${plural(s.weekly.length, 'week')}`}
              weeks={s.weekly.map((w) => w.start)}
              series={[
                { name: 'Applied', color: BLUE, values: s.weekly.map((w) => w.applied) },
                { name: 'Replies', color: ORANGE, values: s.weekly.map((w) => w.replies) },
              ]}
            />
          </section>

          <div className="grid-2">
            <Breakdown title="Role types" note="What you apply for" groups={s.by_role_type} first="Role type" />
            <Breakdown title="Company types" note="A company can have more than one type" groups={s.by_company_kind} first="Type" />
            <Breakdown title="Where you found them" note="Source of each application" groups={s.by_source} first="Source" />
            <Breakdown title="Company size" note="People working there" groups={bySize(s.by_company_size)} first="Size" ordered />
            <Breakdown title="Most applied to" note="Top companies" groups={s.top_companies} first="Company" />
            {funnel.length > 0 && (
              <section className="card">
                <div className="chart-head">
                  <div>
                    <h3>How far they got</h3>
                    <p>All time: applications reaching each stage</p>
                  </div>
                </div>
                <ul className="barlist" aria-label="How far applications got">
                  {funnel.map((f) => (
                    <li key={f.name} aria-label={`${f.name}: ${f.applied}`}>
                      <span className="name">{f.name}</span>
                      <span className="track">
                        <span className="bar" style={{ width: `calc((100% - 40px) * ${f.applied / Math.max(1, funnel[0].applied)})` }} />
                        <span className="val">{f.applied}</span>
                      </span>
                    </li>
                  ))}
                </ul>
              </section>
            )}
          </div>
        </div>
      )}
    </>
  )
}
