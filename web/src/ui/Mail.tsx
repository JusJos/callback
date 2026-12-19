import { useState } from 'react'
import { ApiError, send, useData } from '../api'
import { dayTime, go } from '../lib'
import type { MailFull, MailItem } from '../types'
import { Err, Icon, Logo, Sheet, StatusPill } from './bits'

export function senderParts(from: string): { name: string; addr: string } {
  const m = from.match(/^\s*"?([^"<]*?)"?\s*<([^>]+)>\s*$/)
  if (m) return { name: m[1].trim() || m[2], addr: m[2] }
  return { name: from, addr: '' }
}

export const gmailLink = (id: string) => `https://mail.google.com/mail/u/0/#all/${encodeURIComponent(id)}`

/** The site a link goes to, short: "linkedin.com" for https://www.linkedin.com/comm/jobs/view/…?trackingId=…,
 * "phonepe.com" for https://link.recruiting.phonepe.com/c/eJx… */
export function linkSite(url: string): string {
  let host = ''
  try {
    host = new URL(url).hostname.toLowerCase()
  } catch {
    return 'link'
  }
  const parts = host.replace(/^www\./, '').split('.')
  const twoPart = parts.length >= 3 && /^(co|com|org|net|ac|gov|edu)$/.test(parts[parts.length - 2]) && parts[parts.length - 1].length === 2
  return parts.slice(twoPart ? -3 : -2).join('.')
}

type Piece = string | { url: string } | { blob: string }
const reLink = /https?:\/\/[^\s<>"']+/g
const reBlob = /\S{40,}/g // tracking codes and other run-together text nobody reads

/** A mail's text split into words, links and blobs, so links can show as short chips. */
export function mailPieces(text: string): Piece[] {
  const out: Piece[] = []
  const words = (s: string) => {
    let at = 0
    for (const m of s.matchAll(reBlob)) {
      if (m.index! > at) out.push(s.slice(at, m.index))
      out.push({ blob: m[0] })
      at = m.index! + m[0].length
    }
    if (at < s.length) out.push(s.slice(at))
  }
  let at = 0
  for (const m of text.matchAll(reLink)) {
    let url = m[0]
    for (;;) { // punctuation after a link is not part of it; a ")" is, when the link opened one
      const end = url[url.length - 1]
      if ('.,;:!?]}>*'.includes(end)) url = url.slice(0, -1)
      else if (end === ')' && url.split('(').length < url.split(')').length) url = url.slice(0, -1)
      else break
    }
    let before = text.slice(at, m.index)
    let next = m.index! + url.length
    // "<https://…>", "( https://… )", "[https://…]": the brackets go with the link
    if (/[<([]\s?$/.test(before) && /^\s?[>)\]]/.test(text.slice(next))) {
      before = before.replace(/[<([]\s?$/, '')
      next += text.slice(next).match(/^\s?[>)\]]/)![0].length
    }
    words(before)
    out.push({ url })
    at = next
  }
  words(text.slice(at))
  return out
}

function MailText({ text }: { text: string }) {
  return (
    <div className="mail-text">
      {mailPieces(text).map((p, i) =>
        typeof p === 'string' ? (
          p
        ) : 'url' in p ? (
          <a key={i} className="mail-link" href={p.url} target="_blank" rel="noreferrer noopener" title={p.url}>
            {linkSite(p.url)} ↗
          </a>
        ) : (
          <span key={i} className="mail-blob" title={p.blob}>
            {p.blob.slice(0, 14)}…
          </span>
        ),
      )}
    </div>
  )
}

const leftWhy: Record<string, string> = {
  you: 'You said this isn’t a job mail.',
  rule: 'Like mails you said aren’t job mails.',
  alert: 'A job alert or an ad, not your application.',
  parser: 'Doesn’t look like it’s about an application.',
}

/** The whole mail: the summary first, then who sent it, the subject, and every word of it. */
export function MailSheet({ id, onClose }: { id: string; onClose: () => void }) {
  const { data: m, error } = useData<MailFull>(`/api/mails/${encodeURIComponent(id)}`)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const act = async (path: string) => {
    setBusy(true)
    setErr(null)
    try {
      await send('POST', `/api/mails/${encodeURIComponent(id)}/${path}`)
      onClose()
    } catch (e) {
      setErr((e as ApiError).message)
      setBusy(false)
    }
  }
  const from = m ? senderParts(m.sender) : null
  return (
    <Sheet title="Mail" onClose={onClose}>
      <Err text={error} />
      {!m && !error && <p className="muted">Loading…</p>}
      {m && from && (
        <div className="mail-full">
          <div className="mail-top">
            {m.company ? <Logo name={m.company} src={m.logo} /> : <Logo name={from.name} />}
            <div>
              <div className="mail-headline">{m.headline}</div>
              <div className="mono">{dayTime(m.at)}</div>
            </div>
            {m.status && !m.left_out && <StatusPill status={m.status} />}
          </div>
          {m.gist && <p className="mail-gist">{m.gist}</p>}
          {m.left_out && <p className="note">{leftWhy[m.left_out] ?? leftWhy.parser}</p>}
          <dl className="mail-meta">
            <dt>From</dt>
            <dd>
              <b>{from.name}</b> {from.addr && <span className="faint">{from.addr}</span>}
            </dd>
            <dt>Subject</dt>
            <dd>{m.subject || '(no subject)'}</dd>
            {m.company && (
              <>
                <dt>About</dt>
                <dd>
                  {m.application_id ? (
                    <button className="link" onClick={() => go(`/applications/${m.application_id}`)}>
                      {m.company}
                      {m.role ? ` · ${m.role}` : ''}
                    </button>
                  ) : (
                    m.company
                  )}
                </dd>
              </>
            )}
          </dl>
          {m.text ? (
            <MailText text={m.text} />
          ) : (
            <div className="mail-text">Callback has only this mail’s subject. The Gmail collector sends the rest on its next run.</div>
          )}
          <Err text={err} />
          <div className="actions">
            <a className="btn" href={gmailLink(m.id)} target="_blank" rel="noreferrer">
              <Icon name="out" /> Open in Gmail
            </a>
            {m.left_out ? (
              <button className="btn accent" disabled={busy} onClick={() => act('rescue')}>
                It’s a job mail
              </button>
            ) : (
              <button className="btn ghost" disabled={busy} onClick={() => act('not-job')}>
                Not a job mail
              </button>
            )}
          </div>
        </div>
      )}
    </Sheet>
  )
}

/** Mails the collector found that aren't in your list, and why. Nothing is ever thrown away. */
export function LeftOut() {
  const { data, error } = useData<{ items: MailItem[] }>('/api/left-out')
  const [open, setOpen] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const rescue = async (id: string) => {
    setBusy(id)
    try {
      await send('POST', `/api/mails/${encodeURIComponent(id)}/rescue`)
    } finally {
      setBusy(null)
    }
  }
  const items = data?.items ?? []
  return (
    <>
      <button className="back" onClick={() => go('/needs-you')}>
        <Icon name="back" /> Needs you
      </button>
      <h1 className="display">
        Left out <span className="soft">{data ? items.length : ''}</span>
      </h1>
      <p className="sub" style={{ marginBottom: 18 }}>
        Mails from your job searches that aren’t in your list: alerts, ads, and ones you said aren’t about a job. If one
        is, bring it back.
      </p>
      <Err text={error} />
      {data && items.length === 0 && (
        <div className="card">
          <p className="empty" style={{ margin: 0 }}>
            Nothing left out.
          </p>
        </div>
      )}
      <div className="card rows left-list">
        {items.map((m) => {
          const from = senderParts(m.sender)
          return (
            <div key={m.id} className="left-row">
              <button className="left-main" onClick={() => setOpen(m.id)}>
                <span className="mono">
                  {dayTime(m.at)} · {from.name}
                </span>
                <span className="row-title">{m.subject || m.headline}</span>
                <span className="faint">{leftWhy[m.left_out ?? 'parser']}</span>
              </button>
              <button className="btn small" disabled={busy === m.id} onClick={() => rescue(m.id)}>
                It’s a job
              </button>
            </div>
          )
        })}
      </div>
      {open && <MailSheet id={open} onClose={() => setOpen(null)} />}
    </>
  )
}
