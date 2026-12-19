import { useEffect, useMemo, useState } from 'react'
import { ApiError, send, useData } from '../api'
import { day, dayTime, go, plural, statuses, statusWord } from '../lib'
import type { AppInput, Application, Company, TimelineItem } from '../types'
import { Err, Field, Icon, Logo, Sheet, StatusPill } from './bits'
import { AppRow } from './Home'
import { MailSheet } from './Mail'

const roleTypes = ['SDE', 'Backend', 'Frontend', 'Full stack', 'Mobile', 'Data', 'ML / AI', 'DevOps / Infra', 'Security', 'QA', 'FDE', 'Solutions', 'Product', 'Design', 'Other']
export const sources = ['LinkedIn', 'Naukri', 'Company site', 'Referral', 'Instahyre', 'Wellfound', 'Indeed', 'Cutshort', 'Other']
const workModes = ['', 'Remote', 'Hybrid', 'Onsite']

export function Applications({ query }: { query: URLSearchParams }) {
  const [q, setQ] = useState(query.get('q') ?? '')
  const [status, setStatus] = useState(query.get('status') ?? '')
  const [roleType, setRoleType] = useState('')
  const [source, setSource] = useState('')
  const [sort, setSort] = useState('recent')
  const [debounced, setDebounced] = useState(q)
  useEffect(() => {
    const t = setTimeout(() => setDebounced(q), 200)
    return () => clearTimeout(t)
  }, [q])
  useEffect(() => setStatus(query.get('status') ?? ''), [query])

  const params = new URLSearchParams()
  if (debounced) params.set('q', debounced)
  if (status) params.set('status', status)
  if (roleType) params.set('role_type', roleType)
  if (source) params.set('source', source)
  params.set('sort', sort)
  const { data, error, loading } = useData<{ applications: Application[] }>('/api/applications?' + params)
  const csv = new URLSearchParams(params)
  csv.delete('sort')

  return (
    <>
      <h1 className="display">Applications</h1>
      <div className="filters">
        <div className="search">
          <Icon name="search" />
          <input className="input" type="search" placeholder="Company, role, notes, recruiter…" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Search applications" />
        </div>
        <select className="input" value={status} onChange={(e) => setStatus(e.target.value)} aria-label="Status">
          <option value="">Any status</option>
          <option value="open">Still open</option>
          <option value="ghosted">No reply</option>
          {statuses.map((s) => (
            <option key={s} value={s}>
              {statusWord[s]}
            </option>
          ))}
        </select>
        <select className="input" value={roleType} onChange={(e) => setRoleType(e.target.value)} aria-label="Role type">
          <option value="">Any role type</option>
          {roleTypes.map((r) => (
            <option key={r}>{r}</option>
          ))}
        </select>
        <select className="input" value={source} onChange={(e) => setSource(e.target.value)} aria-label="Source">
          <option value="">Any source</option>
          {sources.map((s) => (
            <option key={s}>{s}</option>
          ))}
        </select>
        <select className="input" value={sort} onChange={(e) => setSort(e.target.value)} aria-label="Sort">
          <option value="recent">Latest news first</option>
          <option value="applied">Newest applied first</option>
          <option value="waiting">Waiting longest</option>
          <option value="company">Company A–Z</option>
        </select>
        <a className="btn ghost small" href={'/api/export.csv?' + csv} download>
          <Icon name="download" /> CSV
        </a>
      </div>
      <Err text={error} />
      <section className={'card' + (loading && data ? ' spin' : '')}>
        <div className="group-head">
          <h2>
            {data ? plural(data.applications.length, 'application') : 'Loading…'}
          </h2>
        </div>
        {data && data.applications.length === 0 && <p className="empty">Nothing matches.</p>}
        <div className="rows">
          {data?.applications.map((a) => (
            <AppRow
              key={a.id}
              a={a}
              end={
                <>
                  <StatusPill status={a.status} ghosted={a.ghosted} />
                  <span>Applied {day(a.applied_on)}</span>
                </>
              }
            />
          ))}
        </div>
      </section>
    </>
  )
}

// ---- one application

export function ApplicationPage({ id }: { id: number }) {
  const { data, error } = useData<{ application: Application; timeline: TimelineItem[] }>(`/api/applications/${id}`)
  const [editing, setEditing] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [reading, setReading] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  if (!data) return error ? <Err text={error} /> : <p className="muted">Loading…</p>
  const a = data.application

  const patch = async (body: AppInput) => {
    setErr(null)
    setSaving(true)
    try {
      await send('PATCH', `/api/applications/${id}`, body)
    } catch (e) {
      setErr((e as ApiError).message)
    } finally {
      setSaving(false)
    }
  }
  const remove = async () => {
    if (!confirm(`Delete ${a.company}${a.role ? ' · ' + a.role : ''}? Its mails move to Left out.`)) return
    await send('DELETE', `/api/applications/${id}`)
    go('/applications', true)
  }
  const notJob = async (mailID: string) => {
    if (!confirm('Not about a job application? It moves to Left out, and mails like it will be left out too.')) return
    await send('POST', `/api/mails/${encodeURIComponent(mailID)}/not-job`)
  }

  const facts: [string, string][] = [
    ['Applied', day(a.applied_on, true)],
    ['Role type', a.role_type],
    ['Source', a.source],
    ['Waiting', a.status === 'applied' ? plural(a.waiting_days, 'day') : ''],
    ['Work mode', a.work_mode],
    ['Location', a.location],
    ['Salary', a.salary],
    ['Referral', a.referral],
    ['Recruiter', a.recruiter],
    ['Job id', a.job_id],
  ]

  return (
    <>
      <button className="back" onClick={() => history.back()}>
        <Icon name="back" /> Back
      </button>
      <div className="head">
        <Logo name={a.company} src={a.logo} big />
        <div>
          <button className="link" onClick={() => go(`/companies/${a.company_id}`)}>
            {a.company}
          </button>
          <h1>{a.role || 'Role not known'}</h1>
        </div>
      </div>

      <div className="actions" style={{ marginBottom: 16 }}>
        <label className="sr" htmlFor="status">
          Status
        </label>
        <select id="status" className="input" style={{ width: 'auto', borderRadius: 999 }} value={a.status} disabled={saving} onChange={(e) => e.target.value !== a.status && patch({ status: e.target.value })}>
          {statuses.map((s) => (
            <option key={s} value={s}>
              {statusWord[s]}
            </option>
          ))}
        </select>
        <button className="btn ghost small" onClick={() => setEditing(true)}>
          Edit details
        </button>
        {a.status === 'applied' && (
          <button className="btn ghost small" onClick={() => patch({ snooze_days: 7 })}>
            No nudge for a week
          </button>
        )}
        {a.job_url && (
          <a className="btn ghost small" href={a.job_url} target="_blank" rel="noopener noreferrer">
            Job post <Icon name="out" />
          </a>
        )}
      </div>
      <Err text={err} />
      {a.next_interview && (
        <p className="note">
          Interview {dayTime(a.next_interview)}
        </p>
      )}

      <dl className="facts">
        {facts
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k}>
              <dt>{k}</dt>
              <dd>{v}</dd>
            </div>
          ))}
      </dl>

      <div className="grid-2" style={{ marginTop: 14 }}>
        <section className="card">
          <div className="group-head">
            <h2>What happened</h2>
          </div>
          <ol className="timeline">
            {data.timeline.map((t, i) => (
              <li key={i}>
                <span className={'dot d-' + t.status} aria-hidden="true" />
                <div>
                  <div className="when">{t.kind === 'interview' ? dayTime(t.at) : day(t.at, true)}</div>
                  <div className="what">{t.title}</div>
                  {t.detail && <div className="detail clip">{t.detail}</div>}
                  {t.sender && <div className="detail faint">{t.sender}</div>}
                  {t.kind === 'interview' && t.on_calendar && <div className="detail">On your calendar</div>}
                  {t.mail_id && (
                    <div className="actions" style={{ marginTop: 4, gap: 14 }}>
                      <button className="link" onClick={() => setReading(t.mail_id!)}>
                        Read mail
                      </button>
                      <button className="link faint" onClick={() => notJob(t.mail_id!)}>
                        Not a job mail
                      </button>
                    </div>
                  )}
                </div>
              </li>
            ))}
          </ol>
        </section>
        <section className="card">
          <div className="group-head">
            <h2>Notes</h2>
            <button className="link" onClick={() => setEditing(true)}>
              Edit
            </button>
          </div>
          <p style={{ whiteSpace: 'pre-wrap', margin: 0 }} className={a.notes ? undefined : 'muted'}>
            {a.notes || 'Salary talks, who you spoke to, what to prepare…'}
          </p>
          <div className="actions" style={{ marginTop: 18 }}>
            <button className="btn danger small" onClick={remove}>
              Delete
            </button>
          </div>
        </section>
      </div>
      {editing && <AppForm app={a} onClose={() => setEditing(false)} />}
      {reading && <MailSheet id={reading} onClose={() => setReading(null)} />}
    </>
  )
}

// ---- add or edit

export function AppForm({ app, onClose }: { app?: Application; onClose: () => void }) {
  const [f, setF] = useState<AppInput>(() =>
    app
      ? {
          company: app.company,
          role: app.role,
          source: app.source,
          applied_on: app.applied_on,
          job_id: app.job_id,
          salary: app.salary,
          location: app.location,
          work_mode: app.work_mode,
          referral: app.referral,
          recruiter: app.recruiter,
          job_url: app.job_url,
          notes: app.notes,
        }
      : { applied_on: new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Kolkata' }), source: '' },
  )
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const { data: cos } = useData<{ companies: Company[] }>('/api/companies')
  const names = useMemo(() => cos?.companies.map((c) => c.name) ?? [], [cos])
  const set = (k: keyof AppInput) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => setF({ ...f, [k]: e.target.value })

  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setErr(null)
    try {
      if (app) {
        await send('PATCH', `/api/applications/${app.id}`, f)
        onClose()
      } else {
        const made = await send<Application>('POST', '/api/applications', f)
        onClose()
        go(`/applications/${made.id}`)
      }
    } catch (e) {
      setErr((e as ApiError).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Sheet title={app ? 'Edit application' : 'Add an application'} onClose={onClose}>
      <form className="form" onSubmit={save}>
        <div className="form-2">
          <Field label="Company">
            <input className="input" required list="companies" value={f.company ?? ''} onChange={set('company')} autoComplete="off" />
            <datalist id="companies">
              {names.map((n) => (
                <option key={n} value={n} />
              ))}
            </datalist>
          </Field>
          <Field label="Role">
            <input className="input" value={f.role ?? ''} onChange={set('role')} placeholder="Backend Engineer" />
          </Field>
          <Field label="Applied on">
            <input className="input" type="date" value={f.applied_on ?? ''} onChange={set('applied_on')} />
          </Field>
          <Field label="Found it on">
            <select className="input" value={f.source ?? ''} onChange={set('source')}>
              <option value="">—</option>
              {sources.map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </Field>
          <Field label="Work mode">
            <select className="input" value={f.work_mode ?? ''} onChange={set('work_mode')}>
              {workModes.map((m) => (
                <option key={m} value={m}>
                  {m || '—'}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Location">
            <input className="input" value={f.location ?? ''} onChange={set('location')} placeholder="Bengaluru" />
          </Field>
          <Field label="Salary">
            <input className="input" value={f.salary ?? ''} onChange={set('salary')} placeholder="18–24 LPA" />
          </Field>
          <Field label="Referral">
            <input className="input" value={f.referral ?? ''} onChange={set('referral')} placeholder="Who referred you" />
          </Field>
          <Field label="Recruiter">
            <input className="input" value={f.recruiter ?? ''} onChange={set('recruiter')} />
          </Field>
          <Field label="Job id">
            <input className="input" value={f.job_id ?? ''} onChange={set('job_id')} />
          </Field>
        </div>
        <Field label="Link to the job">
          <input className="input" type="url" value={f.job_url ?? ''} onChange={set('job_url')} placeholder="https://" />
        </Field>
        <Field label="Notes">
          <textarea className="input" value={f.notes ?? ''} onChange={set('notes')} />
        </Field>
        <Err text={err} />
        <button className="btn accent wide" disabled={busy}>
          {app ? 'Save' : 'Add application'}
        </button>
      </form>
    </Sheet>
  )
}
