import { useData } from '../api'
import { ago, day, dayTime, go, pct, plural, tz, until } from '../lib'
import type { Application, Dashboard, Week } from '../types'
import { Err, Logo, StatusPill } from './bits'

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
      <button className="tab t-waiting" onClick={() => go('/applications?status=applied')}>
        <span>Waiting to hear</span>
        <b>{d.waiting}</b>
      </button>
      <button className="tab t-offer" onClick={() => go('/applications?status=offer')}>
        <span>Offers</span>
        <b>{d.offers}</b>
      </button>
      <div className="body">
        <div className="total">
          {d.total.toLocaleString('en-IN')}
          <small>applications in all</small>
        </div>
        <div className="facts">
          <span className="fact">
            <b>{pct(d.response_rate)}</b> heard back
          </span>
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

export function Home() {
  const { data: d, error } = useData<Dashboard>('/api/dashboard')
  const { data: nudges } = useData<{ nudges: Application[] }>('/api/nudges')
  if (!d) return error ? <Err text={error} /> : <p className="muted">Loading…</p>
  const hour = Number(new Date().toLocaleString('en-US', { hour: 'numeric', hour12: false, timeZone: tz }))
  const hello = hour < 12 ? 'Good morning.' : hour < 17 ? 'Good afternoon.' : 'Good evening.'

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
        <p className="mono">Mail checked {ago(d.last_mail)}</p>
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

      <div className="grid-2">
        <div className="stack">
          {d.questions > 0 && (
            <section className="card">
              <div className="group-head">
                <h2>
                  Needs you <span className="count">({d.questions})</span>
                </h2>
                <button className="link" onClick={() => go('/needs-you')}>
                  Answer
                </button>
              </div>
              <p className="muted" style={{ margin: 0 }}>
                Some mails don't say which company or role they're about. Tell Callback once and it learns.
              </p>
            </section>
          )}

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

          {nudges && nudges.nudges.length > 0 && (
            <section className="card">
              <div className="group-head">
                <h2>
                  Follow up <span className="count">({nudges.nudges.length})</span>
                </h2>
              </div>
              <div className="rows">
                {nudges.nudges.slice(0, 6).map((a) => (
                  <AppRow key={a.id} a={a} end={<span>No reply in {plural(a.waiting_days, 'day')}</span>} />
                ))}
              </div>
            </section>
          )}
        </div>

        <section className="card">
          <div className="group-head">
            <h2>Latest</h2>
            <button className="link" onClick={() => go('/applications')}>
              See all
            </button>
          </div>
          {d.recent.length === 0 ? (
            <p className="empty">Nothing yet.</p>
          ) : (
            <div className="rows">
              {d.recent.map((a) => (
                <AppRow
                  key={a.id}
                  a={a}
                  end={
                    <>
                      <StatusPill status={a.status} ghosted={a.ghosted} />
                      <span>{day(a.last_mail_at ?? a.applied_on)}</span>
                    </>
                  }
                />
              ))}
            </div>
          )}
        </section>
      </div>
    </>
  )
}
