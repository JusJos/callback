import { useEffect, useState } from 'react'
import { ApiError, api, send, useData } from '../api'
import { ago, day } from '../lib'
import { createPasskey, passkeyTrouble } from '../passkey'
import type { Key, Passkey, Settings as SettingsT } from '../types'
import { Err, Field, Icon } from './bits'
import script from '../../../collector/Code.gs?raw'
import manifest from '../../../collector/appsscript.json?raw'

/** The collector with your address and key already in it: paste it and run. */
function filled(url: string, key: string) {
  return script
    .replace("const CALLBACK_URL = '';", `const CALLBACK_URL = '${url}';`)
    .replace("const CALLBACK_KEY = '';", `const CALLBACK_KEY = '${key}';`)
}

export function Settings({ onSignOut }: { onSignOut: () => void }) {
  return (
    <>
      <h1 className="display">Settings</h1>
      <div className="grid-2" style={{ marginTop: 18 }}>
        <div className="stack">
          <Goals />
          <Gmail />
        </div>
        <div className="stack">
          <Passkeys />
          <section className="card">
            <div className="group-head">
              <h2>Your data</h2>
            </div>
            <p className="muted" style={{ marginTop: 0 }}>
              Every application with its notes, as a spreadsheet.
            </p>
            <div className="actions">
              <a className="btn ghost small" href="/api/export.csv" download>
                <Icon name="download" /> Download CSV
              </a>
              <button className="btn ghost small" onClick={onSignOut}>
                Sign out
              </button>
            </div>
          </section>
        </div>
      </div>
    </>
  )
}

function Goals() {
  const { data } = useData<SettingsT>('/api/settings')
  const [f, setF] = useState<SettingsT | null>(null)
  const [msg, setMsg] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)
  useEffect(() => {
    if (data) setF(data)
  }, [data])
  if (!f) return null
  const num = (k: keyof SettingsT) => (e: React.ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: Number(e.target.value) })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr(null)
    setMsg(null)
    try {
      await send('PUT', '/api/settings', f)
      setMsg('Saved.')
    } catch (e) {
      setErr((e as ApiError).message)
    }
  }
  return (
    <form className="card form" onSubmit={save}>
      <div className="group-head">
        <h2>Goal and reminders</h2>
      </div>
      <div className="form-2">
        <Field label="Applications a week">
          <input className="input" type="number" min={1} max={100} value={f.weekly_goal} onChange={num('weekly_goal')} />
        </Field>
        <Field label="Nudge after (days)">
          <input className="input" type="number" min={3} max={90} value={f.nudge_days} onChange={num('nudge_days')} />
        </Field>
        <Field label="Call it no reply after (days)">
          <input className="input" type="number" min={7} max={180} value={f.ghost_days} onChange={num('ghost_days')} />
        </Field>
        <Field label="Read mail since">
          <input className="input" type="date" value={f.scan_since} onChange={(e) => setF({ ...f, scan_since: e.target.value })} />
        </Field>
      </div>
      <Err text={err} />
      <div className="actions">
        <button className="btn">Save</button>
        {msg && <span className="muted">{msg}</span>}
      </div>
    </form>
  )
}

function Gmail() {
  const { data } = useData<{ keys: Key[] }>('/api/keys')
  const [made, setMade] = useState<{ key: string; url: string } | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const [copied, setCopied] = useState('')
  const make = async () => {
    setErr(null)
    try {
      setMade(await send<{ key: string; url: string }>('POST', '/api/keys'))
    } catch (e) {
      setErr((e as ApiError).message)
    }
  }
  const copy = async (what: string, text: string) => {
    await navigator.clipboard.writeText(text)
    setCopied(what)
  }
  const remove = async (k: Key) => {
    if (!confirm(`Remove "${k.name}"? Gmail stops sending mail with it.`)) return
    await send('DELETE', `/api/keys/${k.id}`)
  }
  const keys = data?.keys ?? []
  return (
    <section className="card">
      <div className="group-head">
        <h2>Connect Gmail</h2>
      </div>
      <p className="muted" style={{ marginTop: 0 }}>
        A small script in your own Google account reads only job mail (it can't send, change or delete any) and sends it
        here every 15 minutes. It also puts interviews on your calendar and mails you a summary on Monday mornings.
      </p>
      {made ? (
        <ol className="steps">
          <li>
            Open{' '}
            <a href="https://script.google.com/home/projects/create" target="_blank" rel="noopener noreferrer">
              a new Apps Script project
            </a>{' '}
            and name it Callback.
          </li>
          <li>
            In <b>Project Settings</b> (the gear), tick <b>Show “appsscript.json” manifest file in editor</b>. Open that file
            in the editor, select everything, and paste:
            <div className="actions">
              <button className="btn ghost small" onClick={() => copy('manifest', manifest)}>
                <Icon name="copy" /> {copied === 'manifest' ? 'Copied' : 'Copy settings file'}
              </button>
            </div>
          </li>
          <li>
            Open <b>Code.gs</b>, select everything, and paste the script. Your address and key are already in it.
            <div className="actions">
              <button className="btn accent small" onClick={() => copy('script', filled(made.url, made.key))}>
                <Icon name="copy" /> {copied === 'script' ? 'Copied' : 'Copy script'}
              </button>
            </div>
          </li>
          <li>
            Save, choose <b>start</b> next to Run, and click <b>Run</b>. Google warns that it hasn't checked the app: it's your
            own script, so click <b>Advanced</b>, <b>Go to Callback</b>, then <b>Allow</b>.
          </li>
          <li>The log says Connected. Older mail comes in over the next hour.</li>
        </ol>
      ) : (
        <div className="actions">
          <button className="btn accent" onClick={make}>
            {keys.length ? 'Connect again with a new key' : 'Connect Gmail'}
          </button>
        </div>
      )}
      <Err text={err} />
      {keys.length > 0 && (
        <div className="rows" style={{ marginTop: 12 }}>
          {keys.map((k) => (
            <div className="row" key={k.id}>
              <span />
              <span>
                <div className="row-title">{k.name}</div>
                <div className="row-sub">
                  Made {day(k.created_at, true)} · used {ago(k.last_used)}
                </div>
              </span>
              <button className="link" onClick={() => remove(k)}>
                Remove
              </button>
            </div>
          ))}
        </div>
      )}
    </section>
  )
}

function Passkeys() {
  const { data } = useData<{ passkeys: Passkey[] }>('/api/passkeys')
  const [err, setErr] = useState<string | null>(null)
  const add = async () => {
    setErr(null)
    try {
      const opts = await api<{ publicKey: Record<string, unknown> }>('POST', '/api/auth/register/begin', {})
      const cred = await createPasskey(opts.publicKey)
      await send('POST', '/api/auth/register/finish', cred)
    } catch (e) {
      const t = passkeyTrouble(e)
      setErr(t === 'cancelled' ? null : t === 'exists' ? 'This device already has a passkey for Callback.' : (e as Error).message)
    }
  }
  const remove = async (p: Passkey) => {
    if (!confirm(`Remove the passkey "${p.name}"?`)) return
    try {
      await send('DELETE', `/api/passkeys/${encodeURIComponent(p.id)}`)
    } catch (e) {
      setErr((e as ApiError).message)
    }
  }
  const list = data?.passkeys ?? []
  return (
    <section className="card">
      <div className="group-head">
        <h2>
          Passkeys <span className="count">({list.length})</span>
        </h2>
        <button className="link" onClick={add}>
          + Add
        </button>
      </div>
      <p className="muted" style={{ marginTop: 0 }}>
        Sign in with Face ID, a fingerprint or your screen lock. Add one on each device you use.
      </p>
      <Err text={err} />
      <div className="rows">
        {list.map((p) => (
          <div className="row" key={p.id}>
            <span />
            <span>
              <div className="row-title">{p.name || 'Passkey'}</div>
              <div className="row-sub">
                Added {day(p.created_at, true)} · used {ago(p.last_used)}
              </div>
            </span>
            {list.length > 1 && (
              <button className="link" onClick={() => remove(p)}>
                Remove
              </button>
            )}
          </div>
        ))}
      </div>
    </section>
  )
}
