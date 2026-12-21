import { useState } from 'react'
import { useData } from '../api'
import { ago, cx, day, dayTime, go, plural, toDate, tz, until } from '../lib'
import type { Application, Company, Dashboard, MailItem, Week } from '../types'
import { Err, Logo, StatusPill } from './bits'
import { MailSheet } from './Mail'
import { Legend, Snake } from './Timeline'

/** The week's goal as a fan of lines meeting at the count: one line per application the goal asks for. */
export function Dial({ week }: { week: Week }) {
  const n = Math.max(1, Math.min(week.goal, 30))
  const done = Math.min(week.done, n)
  const P = { x: 200, y: 196 }
  const R = 178
  const lines = Array.from({ length: n }, (_, i) => {
    const t = n === 1 ? 0.5 : i / (n - 1)
    const a = ((84 + t * 92) * Math.PI) / 180 // from just right of straight up, round to the left
    const end = { x: P.x + R * Math.cos(a), y: P.y - R * Math.sin(a) }
    const lab = { x: P.x + (R + 14) * Math.cos(a), y: P.y - (R + 14) * Math.sin(a) }
    const ca = a - 0.55 // the bend: lines sweep in from below, like a clock's hands
    const c = { x: P.x + R * 0.42 * Math.cos(ca), y: P.y - R * 0.42 * Math.sin(ca) }
    return { i, end, lab, d: `M${end.x.toFixed(1)} ${end.y.toFixed(1)} Q${c.x.toFixed(1)} ${c.y.toFixed(1)} ${P.x} ${P.y}` }
  })
  return (
    <svg className="dial" viewBox="0 0 400 230" role="img" aria-label={`${week.done} of ${week.goal} applications this week`}>
      {lines.map((l) => (
        <path key={l.i} d={l.d} className={l.i < done ? (l.i === done - 1 ? 'now' : 'on') : undefined} />
      ))}
      {lines.map((l) => (
        <text key={l.i} x={l.lab.x} y={l.lab.y + 3} textAnchor="middle" className={l.i < done ? 'on' : undefined}>
          {String(l.i + 1).padStart(2, '0')}
        </text>
      ))}
      <text className="big" x={P.x + 12} y={P.y + 26}>
        {week.done}
        <tspan className="of" dx="6" fontSize="30">
          / {week.goal}
        </tspan>
      </text>
    </svg>
  )
}

const dayNames = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']

function GoalCard({ week }: { week: Week }) {
  const today = (new Date(new Date().toLocaleString('en-US', { timeZone: tz })).getDay() + 6) % 7
  const left = Math.max(0, week.goal - week.done)
  return (
    <div className="card dial-card">
      <div className="streak">
        <span className="mono">This week's goal</span>
        <span className="mono">{left === 0 ? 'Goal met' : `${left} to go`}</span>
      </div>
      <Dial week={week} />
      <div className="week-days" aria-label="Applications per day this week">
        {week.days.map((c, i) => (
          <div key={i} className={c > 0 ? 'some' : undefined}>
            <b aria-label={`${dayNames[i]}: ${c}`}>{c}</b>
            <span className={i === today ? 'today' : undefined}>{dayNames[i].slice(0, 1)}</span>
          </div>
        ))}
      </div>
      <div className="streak">
        <span>
          <b>{plural(week.streak, 'week')}</b> <span className="muted">in a row</span>
        </span>
        <span className="muted">Best {plural(week.best, 'week')}</span>
      </div>
    </div>
  )
}

/** Where everything stands: the open stages as cards tucked into a wallet that holds the totals. */
function Wallet({ d }: { d: Dashboard }) {
  return (
    <div className="wallet">
      <button className="tab t-interview" onClick={() => go('/applications?status=interview')}>
        <span>Interviewing</span>
        <b>{d.interviewing}</b>
      </button>
      <button className="tab t-assessment" onClick={() => go('/applications?status=assessment')}>
        <span>Assessments</span>
        <b>{d.assessing}</b>
      </button>
      <button className="tab t-waiting" onClick={() => go('/applications?status=applied')}>
        <span>Waiting to hear</span>
        <b>{d.waiting}</b>
      </button>
      <button className="tab t-offer" onClick={() => go('/applications?status=offer')}>
        <span>Offers</span>
        <b>{d.offers}</b>
      </button>
      <div className="body">
        <div className="odds">
          <span className="k">Your odds</span>
          {d.replied > 0 ? (
            <div className="big">
              1 <em>in</em> {d.reply_every}
            </div>
          ) : (
            <div className="big">{d.total.toLocaleString('en-IN')}</div>
          )}
          <small>
            {d.replied > 0
              ? `applications gets a real answer · ${d.replied} of ${d.total} so far`
              : d.total > 0
                ? 'sent, no real answer yet. Thank-you mails don’t count'
                : 'applications so far'}
          </small>
        </div>
        <div className="kpis">
          <div className="kpi">
            <span className="k">Usually hear in</span>
            <b>{d.days_to_reply >= 0 ? plural(Math.max(1, Math.round(d.days_to_reply)), 'day') : '—'}</b>
            <small>
              {d.days_to_reply >= 0
                ? `Nothing by day ${Math.max(1, Math.round(d.days_to_reply)) + 3}? Nudge them`
                : 'Shows after your first answer'}
            </small>
          </div>
          <button
            className={cx('kpi', d.nudges > 0 && 'hot')}
            onClick={() => document.getElementById('follow-up')?.scrollIntoView({ behavior: 'smooth' })}
          >
            <span className="k">Follow up now</span>
            <b>{d.nudges}</b>
            <small>{d.nudges > 0 ? `Quiet for ${d.nudge_days}+ days` : 'Nobody to chase'}</small>
          </button>
          <div className="kpi">
            <span className="k">Good answers</span>
            <b>{d.replied > 0 ? `${d.moved_on} of ${d.replied}` : '—'}</b>
            <small>{d.replied > 0 ? 'of your answers were a test or an interview' : 'A test or interview counts'}</small>
          </div>
          <div className={cx('kpi', d.total > 0 && d.since_last >= 4 && 'hot')}>
            <span className="k">Last 7 days</span>
            <b>{plural(d.last7, 'sent', 'sent')}</b>
            <small>
              {d.total > 0 && d.since_last >= 4
                ? `Last one ${plural(d.since_last, 'day')} ago`
                : d.last7 > d.prev7
                  ? `▲ up from ${d.prev7} the week before`
                  : d.last7 < d.prev7
                    ? `▼ down from ${d.prev7} the week before`
                    : 'Same as the week before'}
            </small>
          </div>
        </div>
        {d.works && (
          <div className="lead">
            <span aria-hidden>✓</span>
            <span>
              <b>{d.works.name}</b> {d.works.by === 'source' ? 'applications' : 'roles'} get answers{' '}
              <b>{d.works.times}×</b> more often ({d.works.replied} of {d.works.applied}). Do more of these.
            </span>
          </div>
        )}
        {d.cold && (
          <div className="lead cold">
            <span aria-hidden>✕</span>
            <span>
              <b>
                {d.cold.applied} {d.cold.name}
              </b>{' '}
              {d.cold.by === 'source' ? 'applications' : 'roles'}, not one answer yet. Try another way in.
            </span>
          </div>
        )}
        <div className="facts">
          <button className="fact" onClick={() => go('/applications')}>
            <b>{d.total.toLocaleString('en-IN')}</b> in all
          </button>
          <button className="fact" onClick={() => go('/applications?status=rejected')}>
            <b>{d.rejected}</b> rejected
          </button>
          <button className="fact" onClick={() => go('/applications?status=ghosted')}>
            <b>{d.ghosted}</b> no reply
          </button>
        </div>
      </div>
    </div>
  )
}

export function AppRow({ a, end }: { a: Application; end?: React.ReactNode }) {
  return (
    <button className="row" onClick={() => go(`/applications/${a.id}`)}>
      <Logo name={a.company} src={a.logo} />
      <span>
        <div className="row-title">{a.company}</div>
        <div className="row-sub">{a.role || 'Role not known'}</div>
      </span>
      <span className="row-end">{end ?? <StatusPill status={a.status} ghosted={a.ghosted} />}</span>
    </button>
  )
}

/** Your companies as a strip of logos: tap one to see what you applied for there, and only its mails below. */
function CompanyStrip({ companies, pick }: { companies: Company[]; pick: number }) {
  return (
    <div className="cstrip" role="tablist" aria-label="Filter by company">
      <button role="tab" aria-selected={pick === 0} className={cx('cchip', pick === 0 && 'on')} onClick={() => go('/', true)}>
        <span className="logo letter all">✦</span>
        <span>All</span>
      </button>
      {companies.map((c) => (
        <button
          key={c.id}
          role="tab"
          aria-selected={pick === c.id}
          className={cx('cchip', pick === c.id && 'on')}
          onClick={() => go(pick === c.id ? '/' : `/?company=${c.id}`, true)}
        >
          <Logo name={c.name} src={c.logo} />
          <span>{c.name}</span>
          <b>{c.applications}</b>
        </button>
      ))}
    </div>
  )
}

function CompanyRoles({ c }: { c: Company }) {
  const { data } = useData<{ applications: Application[] }>(`/api/applications?company=${c.id}`)
  return (
    <section className="card company-roles">
      <div className="group-head">
        <h2>
          <Logo name={c.name} src={c.logo} /> {c.name} <span className="count">({c.applications})</span>
        </h2>
        <button className="link" onClick={() => go(`/companies/${c.id}`)}>
          Company
        </button>
      </div>
      <div className="rows">
        {data?.applications.map((a) => (
          <button key={a.id} className="row" onClick={() => go(`/applications/${a.id}`)}>
            <span>
              <div className="row-title">{a.role || 'Role not known'}</div>
              <div className="row-sub">Applied {day(a.applied_on)}</div>
            </span>
            <span className="row-end">
              <StatusPill status={a.status} ghosted={a.ghosted} />
            </span>
          </button>
        ))}
      </div>
    </section>
  )
}

/** When the Gmail collector last called in (it runs every 15 minutes), and when the newest mail came. A quiet
 * inbox is not a broken collector, so they are told apart; only a collector that stopped calling is a warning. */
function Checked({ checked, newest }: { checked: string | null; newest: string | null }) {
  if (!checked) return <p className="mono">Newest mail {ago(newest)}</p>
  const late = Date.now() - toDate(checked).getTime() > 45 * 60000
  return (
    <p className={cx('mono', late && 'checked-late')}>
      Gmail checked {ago(checked)}
      {newest && ` · newest mail ${ago(newest)}`}
      {late && (
        <>
          {' · '}
          <button className="link" onClick={() => go('/settings')}>
            the collector may have stopped
          </button>
        </>
      )}
    </p>
  )
}

export function Home({ query }: { query: URLSearchParams }) {
  const pick = Number(query.get('company') ?? 0) || 0
  const [limit, setLimit] = useState(30)
  const [open, setOpen] = useState<string | null>(null)
  const { data: d, error } = useData<Dashboard>('/api/dashboard')
  const { data: nudges } = useData<{ nudges: Application[] }>('/api/nudges')
  const { data: cs } = useData<{ companies: Company[] }>('/api/companies')
  const { data: act } = useData<{ items: MailItem[] }>(`/api/activity?limit=${limit}${pick ? `&company=${pick}` : ''}`)
  if (!d) return error ? <Err text={error} /> : <p className="muted">Loading…</p>
  const hour = Number(new Date().toLocaleString('en-US', { hour: 'numeric', hour12: false, timeZone: tz }))
  const hello = hour < 12 ? 'Good morning.' : hour < 17 ? 'Good afternoon.' : 'Good evening.'
  const companies = cs?.companies ?? []
  const picked = companies.find((c) => c.id === pick)
  const items = act?.items ?? []

  return (
    <>
      <div className="stack" style={{ marginBottom: 22 }}>
        <h1 className="display">
          {hello}{' '}
          <span className="soft">
            {d.upcoming.length > 0
              ? `${plural(d.upcoming.length, 'interview')} coming up.`
              : d.questions > 0
                ? `${plural(d.questions, 'mail')} need${d.questions === 1 ? 's' : ''} you.`
                : d.total === 0
                  ? 'Nothing tracked yet.'
                  : `${plural(d.open, 'application')} still open.`}
          </span>
        </h1>
        <Checked checked={d.checked} newest={d.last_mail} />
      </div>

      {d.total === 0 && (
        <div className="note" style={{ marginBottom: 14 }}>
          Connect Gmail in <button className="link" onClick={() => go('/settings')}>Settings</button> and your applications
          appear here on their own. Or add one with the orange button.
        </div>
      )}

      <div className="home-hero">
        <Wallet d={d} />
        <GoalCard week={d.week} />
      </div>

      {d.questions > 0 && (
        <button className="needs-banner" onClick={() => go('/needs-you')}>
          <b>{plural(d.questions, 'mail')} need{d.questions === 1 ? 's' : ''} you</b>
          <span>Tap a suggestion and it’s done</span>
        </button>
      )}

      {companies.length > 0 && <CompanyStrip companies={companies} pick={pick} />}
      {picked && <CompanyRoles c={picked} />}

      <section className="road-wrap">
        <div className="group-head">
          <h2>
            {picked ? `Mails from ${picked.name}` : 'What happened'} <span className="count">({items.length})</span>
          </h2>
          <Legend />
        </div>
        {act && items.length === 0 ? (
          <p className="empty">No mails yet{picked ? ' from ' + picked.name : ''}.</p>
        ) : (
          <Snake items={items} onOpen={setOpen} />
        )}
        {items.length >= limit && limit < 500 && (
          <div className="actions" style={{ justifyContent: 'center', marginTop: 8 }}>
            <button className="btn ghost" onClick={() => setLimit((l) => Math.min(500, l + 30))}>
              Show older
            </button>
          </div>
        )}
      </section>

      <div className="grid-2">
        <section className="card">
          <div className="group-head">
            <h2>
              Coming up <span className="count">({d.upcoming.length})</span>
            </h2>
          </div>
          {d.upcoming.length === 0 ? (
            <p className="empty">No interviews booked. They show up here from your mail.</p>
          ) : (
            <div className="rows">
              {d.upcoming.map((a) => (
                <AppRow
                  key={a.id}
                  a={a}
                  end={
                    <>
                      <b>{until(a.next_interview!)}</b>
                      <span>{dayTime(a.next_interview!)}</span>
                    </>
                  }
                />
              ))}
            </div>
          )}
        </section>

        <section className="card" id="follow-up">
          <div className="group-head">
            <h2>
              Follow up <span className="count">({nudges?.nudges.length ?? 0})</span>
            </h2>
          </div>
          {!nudges || nudges.nudges.length === 0 ? (
            <p className="empty">Nobody to chase right now.</p>
          ) : (
            <div className="rows">
              {nudges.nudges.slice(0, 6).map((a) => (
                <AppRow key={a.id} a={a} end={<span>No reply in {plural(a.waiting_days, 'day')}</span>} />
              ))}
            </div>
          )}
        </section>
      </div>
      {open && <MailSheet id={open} onClose={() => setOpen(null)} />}
    </>
  )
}
