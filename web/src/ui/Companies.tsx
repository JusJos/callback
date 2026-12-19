import { useEffect, useMemo, useState } from 'react'
import { ApiError, send, useData } from '../api'
import { day, go, plural, tags } from '../lib'
import type { Application, Company } from '../types'
import { Err, Field, Icon, Logo, Sheet, StatusPill } from './bits'
import { AppRow } from './Home'

export function Companies() {
  const [q, setQ] = useState('')
  const [kind, setKind] = useState('')
  const [debounced, setDebounced] = useState('')
  useEffect(() => {
    const t = setTimeout(() => setDebounced(q), 200)
    return () => clearTimeout(t)
  }, [q])
  const { data, error } = useData<{ companies: Company[] }>('/api/companies?q=' + encodeURIComponent(debounced))
  const kinds = useMemo(() => {
    const seen = new Map<string, number>()
    data?.companies.forEach((c) => tags(c.kind).forEach((t) => seen.set(t, (seen.get(t) ?? 0) + 1)))
    return [...seen.entries()].sort((a, b) => b[1] - a[1]).map(([t]) => t)
  }, [data])
  const shown = data?.companies.filter((c) => !kind || tags(c.kind).includes(kind)) ?? []

  return (
    <>
      <h1 className="display">
        Companies <span className="soft">{data ? data.companies.length : ''}</span>
      </h1>
      <div className="filters">
        <div className="search">
          <Icon name="search" />
          <input className="input" type="search" placeholder="Find a company" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Find a company" />
        </div>
        <button className="btn ghost small" onClick={() => go('/applications')}>
          All applications
        </button>
      </div>
      {kinds.length > 0 && (
        <div className="chips" style={{ marginBottom: 14 }} role="group" aria-label="Company type">
          <button className="chip" aria-pressed={kind === ''} onClick={() => setKind('')}>
            All
          </button>
          {kinds.map((k) => (
            <button key={k} className="chip" aria-pressed={kind === k} onClick={() => setKind(kind === k ? '' : k)}>
              {k}
            </button>
          ))}
        </div>
      )}
      <Err text={error} />
      {data && shown.length === 0 && <p className="empty">No companies yet.</p>}
      <div className="companies">
        {shown.map((c) => (
          <button key={c.id} className="co" onClick={() => go(`/companies/${c.id}`)}>
            <Logo name={c.name} src={c.logo} />
            <span style={{ minWidth: 0 }}>
              <div className="co-name">{c.name}</div>
              <div className="co-kind">{tags(c.kind).join(' · ') || c.industry || c.domain || 'Type not known'}</div>
            </span>
            <span className="co-foot">
              <span>{plural(c.applications, 'application')}</span>
              <span>
                {[c.offers && plural(c.offers, 'offer'), c.interviews && plural(c.interviews, 'interview'), c.rejected && `${c.rejected} rejected`]
                  .filter(Boolean)
                  .join(' · ') || (c.open ? 'Waiting' : '')}
              </span>
            </span>
          </button>
        ))}
      </div>
    </>
  )
}

export function CompanyPage({ id }: { id: number }) {
  const { data, error } = useData<{ company: Company; applications: Application[] }>(`/api/companies/${id}`)
  const [editing, setEditing] = useState(false)
  if (!data) return error ? <Err text={error} /> : <p className="muted">Loading…</p>
  const c = data.company
  const facts: [string, string][] = [
    ['Type', tags(c.kind).join(', ')],
    ['Size', c.size ? c.size + ' people' : ''],
    ['Industry', c.industry],
    ['Website', c.domain],
  ]
  return (
    <>
      <button className="back" onClick={() => history.back()}>
        <Icon name="back" /> Back
      </button>
      <div className="head">
        <Logo name={c.name} src={c.logo} big />
        <div>
          <h1>{c.name}</h1>
          <p className="muted" style={{ margin: '4px 0 0' }}>
            {plural(c.applications, 'application')} · last news {day(c.last_at)}
          </p>
        </div>
      </div>
      <div className="actions" style={{ marginBottom: 16 }}>
        <button className="btn ghost small" onClick={() => setEditing(true)}>
          Edit company
        </button>
        {c.domain && (
          <a className="btn ghost small" href={'https://' + c.domain} target="_blank" rel="noopener noreferrer">
            {c.domain} <Icon name="out" />
          </a>
        )}
      </div>
      <dl className="facts">
        {facts.map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd className={v ? undefined : 'faint'}>{v || 'Not known'}</dd>
          </div>
        ))}
      </dl>
      <section className="card" style={{ marginTop: 14 }}>
        <div className="group-head">
          <h2>Applications</h2>
        </div>
        <div className="rows">
          {data.applications.map((a) => (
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
      {editing && <CompanyForm c={c} onClose={() => setEditing(false)} />}
    </>
  )
}

const suggested = ['Product', 'Startup', 'IT services', 'Large', 'Fintech', 'Bank', 'Consulting', 'Health', 'Hardware', 'Auto / Aero', 'Education', 'Government']

function CompanyForm({ c, onClose }: { c: Company; onClose: () => void }) {
  const [name, setName] = useState(c.name)
  const [domain, setDomain] = useState(c.domain)
  const [kind, setKind] = useState(tags(c.kind))
  const [size, setSize] = useState(c.size)
  const [industry, setIndustry] = useState(c.industry)
  const [extra, setExtra] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const toggle = (t: string) => setKind(kind.includes(t) ? kind.filter((k) => k !== t) : [...kind, t])
  const all = [...new Set([...suggested, ...kind])]

  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr(null)
    const k = extra.trim() ? [...kind, ...tags(extra)] : kind
    try {
      const out = await send<{ merged?: boolean }>('PATCH', `/api/companies/${c.id}`, { name, domain, kind: k.join(','), size, industry })
      onClose()
      if (out && 'merged' in out && out.merged) go('/companies', true)
    } catch (e) {
      setErr((e as ApiError).message)
    }
  }
  return (
    <Sheet title="Edit company" onClose={onClose}>
      <form className="form" onSubmit={save}>
        <Field label="Name">
          <input className="input" required value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <p className="faint" style={{ margin: '-6px 0 0', fontSize: 13 }}>
          Renaming it to a company you already have puts the two together.
        </p>
        <div className="field">
          <span>Type</span>
          <div className="chips">
            {all.map((t) => (
              <button type="button" key={t} className="chip" aria-pressed={kind.includes(t)} onClick={() => toggle(t)}>
                {t}
              </button>
            ))}
          </div>
          <input className="input" value={extra} onChange={(e) => setExtra(e.target.value)} placeholder="Another type, e.g. Gaming" aria-label="Another type" />
        </div>
        <div className="form-2">
          <Field label="Website">
            <input className="input" value={domain} onChange={(e) => setDomain(e.target.value)} placeholder="acme.com" />
          </Field>
          <Field label="Size">
            <select className="input" value={size} onChange={(e) => setSize(e.target.value)}>
              {['', '1–50', '51–200', '201–1k', '1k–10k', '10k+'].map((s) => (
                <option key={s} value={s}>
                  {s ? s + ' people' : 'Not known'}
                </option>
              ))}
            </select>
          </Field>
        </div>
        <Field label="Industry">
          <input className="input" value={industry} onChange={(e) => setIndustry(e.target.value)} />
        </Field>
        <Err text={err} />
        <button className="btn accent wide">Save</button>
      </form>
    </Sheet>
  )
}
