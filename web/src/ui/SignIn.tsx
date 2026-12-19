import { useState } from 'react'
import { ApiError, api } from '../api'
import { createPasskey, passkeysWork, passkeyTrouble, signWithPasskey } from '../passkey'
import { Err, Field } from './bits'

export function SignIn({ setUp, onIn }: { setUp: boolean; onIn: () => void }) {
  const [code, setCode] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const run = async (f: () => Promise<void>) => {
    setBusy(true)
    setErr(null)
    try {
      await f()
      onIn()
    } catch (e) {
      const t = passkeyTrouble(e)
      setErr(
        t === 'cancelled'
          ? null
          : t === 'exists'
            ? 'This device already has a passkey for Callback. Sign in instead.'
            : t === 'address'
              ? 'Passkeys need the https address of Callback.'
              : (e as ApiError).message,
      )
    } finally {
      setBusy(false)
    }
  }
  const create = (e: React.FormEvent) => {
    e.preventDefault()
    run(async () => {
      const opts = await api<{ publicKey: Record<string, unknown> }>('POST', '/api/auth/register/begin', { setup_code: code })
      await api('POST', '/api/auth/register/finish', await createPasskey(opts.publicKey))
    })
  }
  const signIn = () =>
    run(async () => {
      const opts = await api<{ publicKey: Record<string, unknown> }>('POST', '/api/auth/login/begin')
      await api('POST', '/api/auth/login/finish', await signWithPasskey(opts.publicKey))
    })

  return (
    <div className="center">
      <div className="signin">
        <span className="mono">Job applications, tracked from your mail</span>
        <h1 className="display">
          Callback<span className="soft">.</span>
        </h1>
        {!passkeysWork() && <p className="note">This browser can't use passkeys here. Open Callback at its https address.</p>}
        {setUp ? (
          <>
            <p className="muted" style={{ margin: 0 }}>
              Sign in with the passkey on this device.
            </p>
            <Err text={err} />
            <button className="btn accent wide" onClick={signIn} disabled={busy}>
              Sign in with passkey
            </button>
          </>
        ) : (
          <form className="form" onSubmit={create}>
            <p className="muted" style={{ margin: 0 }}>
              First time here. Enter the set-up code from the server, then make a passkey: Face ID, a fingerprint or your
              screen lock. No password.
            </p>
            <Field label="Set-up code">
              <input className="input" value={code} onChange={(e) => setCode(e.target.value)} autoComplete="one-time-code" required />
            </Field>
            <Err text={err} />
            <button className="btn accent wide" disabled={busy || !code.trim()}>
              Make my passkey
            </button>
          </form>
        )}
      </div>
    </div>
  )
}
