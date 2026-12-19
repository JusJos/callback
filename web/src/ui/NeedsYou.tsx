import { useState } from 'react'
import { ApiError, send, useData } from '../api'
import { day, go, statusWord } from '../lib'
import type { AppChoice, MailItem, Question, Suggestions } from '../types'
import { Err, Field } from './bits'
import { MailSheet, senderParts } from './Mail'

export function NeedsYou() {
  const { data, error } = useData<{ questions: Question[] }>('/api/questions')
  const { data: left } = useData<{ items: MailItem[] }>('/api/left-out')
  const { data: sug } = useData<Suggestions>('/api/suggestions')
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      <div className="group-head" style={{ alignItems: 'baseline' }}>
        <h1 className="display">
          Needs you <span className="soft">{data ? data.questions.length : ''}</span>
        </h1>
        <button className="link" onClick={() => go('/left-out')}>
          Left out{left ? ` (${left.items.length})` : ''}
        </button>
      </div>
      <p className="sub" style={{ marginBottom: 18 }}>
        Tap a suggestion and it’s done. Callback remembers your answer and files mails like it by itself.
      </p>
      <datalist id="dl-roles">
        {sug?.roles.map((r) => <option key={r} value={r} />)}
      </datalist>
      <datalist id="dl-companies">
        {sug?.companies.map((c) => <option key={c} value={c} />)}
      </datalist>
      <Err text={error} />
      {data && data.questions.length === 0 && (
        <div className="card">
          <p className="empty" style={{ margin: 0 }}>
            All clear. Nothing needs you.
          </p>
        </div>
      )}
      <div className="grid-2">
        {data?.questions.map((q) => (
          <Ask key={q.id} q={q} onRead={setOpen} />
        ))}
      </div>
      {open && <MailSheet id={open} onClose={() => setOpen(null)} />}
    </>
  )
}

const asks = {
  company: 'Which company is this from?',
  role: 'Which role is this about?',
  which: 'Which application is this about?',
  time: 'When is the interview?',
}

function Ask({ q, onRead }: { q: Question; onRead: (id: string) => void }) {
  const [company, setCompany] = useState('')
  const [role, setRole] = useState(q.role ?? '')
  const [pick, setPick] = useState<number | 'new' | null>(null)
  const guess = q.kind === 'time' ? (q.choices as { guess: string }).guess : ''
  const [date, setDate] = useState(guess)
  const [time, setTime] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const answer = async (body: object) => {
    setBusy(true)
    setErr(null)
    try {
      await send('POST', `/api/questions/${q.id}/answer`, body)
    } catch (e) {
      setErr((e as ApiError).message)
      setBusy(false)
    }
  }
  const save = (e: React.FormEvent) => {
    e.preventDefault()
    switch (q.kind) {
      case 'company':
        return answer({ company, role })
      case 'role':
        return answer({ role })
      case 'which':
        return answer(pick === 'new' ? { new: true } : { application_id: pick })
      case 'time': {
        const start = new Date(`${date}T${time || '10:00'}:00+05:30`)
        return answer({ start: start.toISOString(), end: new Date(start.getTime() + 3600_000).toISOString() })
      }
    }
  }
  const ready =
    q.kind === 'company' ? company.trim() !== '' : q.kind === 'role' ? role.trim() !== '' : q.kind === 'which' ? pick !== null : date !== '' && time !== ''
  const list = Array.isArray(q.choices) ? q.choices : []
  // what to tap: from the mail first (the server reads it), then what was offered when it asked
  const taps = [...(q.suggest ?? []), ...((q.kind === 'company' || q.kind === 'role' ? list : []) as string[])].filter(
    (v, i, all) => v && all.findIndex((w) => w.toLowerCase() === v.toLowerCase()) === i,
  ).slice(0, 8)
  const from = q.mail ? senderParts(q.mail.sender) : null

  return (
    <form className="card q" onSubmit={save}>
      {q.mail && from && (
        <div className="mail">
          <span className="mono">
            {day(q.mail.received_at, true)} · {from.name}
          </span>
          <span className="subject">{q.mail.headline || q.mail.subject}</span>
          {(q.mail.gist || q.mail.snippet) && <span className="snippet">{q.mail.gist || q.mail.snippet}</span>}
          <button type="button" className="link" style={{ justifySelf: 'start' }} onClick={() => onRead(q.mail!.id)}>
            Read mail
          </button>
        </div>
      )}
      <div className="ask">
        {asks[q.kind]}
        {q.company && q.kind !== 'company' && <span className="faint"> {q.company}</span>}
      </div>

      {q.kind === 'company' && (
        <>
          {taps.length > 0 && (
            <div className="chips" aria-label="Tap to answer">
              {taps.map((c) => (
                <button type="button" key={c} className="chip tap" disabled={busy} onClick={() => answer({ company: c, role })}>
                  {c}
                </button>
              ))}
            </div>
          )}
          <div className="form-2">
            <Field label="Or type it">
              <input className="input" list="dl-companies" value={company} onChange={(e) => setCompany(e.target.value)} placeholder="Acme" />
            </Field>
            <Field label="Role, if you know it">
              <input className="input" list="dl-roles" value={role} onChange={(e) => setRole(e.target.value)} />
            </Field>
          </div>
        </>
      )}

      {q.kind === 'role' && (
        <>
          {taps.length > 0 && (
            <div className="chips" aria-label="Tap to answer">
              {taps.map((r) => (
                <button type="button" key={r} className="chip tap" disabled={busy} onClick={() => answer({ role: r })}>
                  {r}
                </button>
              ))}
            </div>
          )}
          <Field label="Or type it">
            <input className="input" list="dl-roles" value={role} onChange={(e) => setRole(e.target.value)} placeholder="Backend Engineer" />
          </Field>
        </>
      )}

      {q.kind === 'which' && (
        <div className="stack" role="radiogroup" aria-label={asks.which}>
          {(list as AppChoice[]).map((c) => (
            <label key={c.id} className="choice">
              <input type="radio" name={'q' + q.id} checked={pick === c.id} onChange={() => setPick(c.id)} />
              <span>
                <b>{c.role || 'Role not known'}</b>
                <br />
                <span className="muted">
                  Applied {day(c.applied_on)} · {statusWord[c.status] ?? c.status}
                </span>
              </span>
            </label>
          ))}
          <label className="choice">
            <input type="radio" name={'q' + q.id} checked={pick === 'new'} onChange={() => setPick('new')} />
            <span>
              <b>A new application</b>
            </span>
          </label>
        </div>
      )}

      {q.kind === 'time' && (
        <div className="form-2">
          <Field label="Day">
            <input className="input" type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          </Field>
          <Field label="Time (India)">
            <input className="input" type="time" value={time} onChange={(e) => setTime(e.target.value)} />
          </Field>
        </div>
      )}

      <Err text={err} />
      <div className="actions">
        <button className="btn accent" disabled={!ready || busy}>
          Save
        </button>
        <button type="button" className="btn ghost" disabled={busy} onClick={() => answer({ not_job: true })}>
          Not a job mail
        </button>
        <button type="button" className="link" disabled={busy} onClick={() => answer({ skip: true })}>
          Skip
        </button>
      </div>
    </form>
  )
}
