import { useCallback, useEffect, useMemo, useState } from 'react'
import { api, changed, useData, whenSignedOut } from './api'
import { go, usePath } from './lib'
import type { Dashboard } from './types'
import { AppForm, ApplicationPage, Applications } from './ui/Applications'
import { Icon } from './ui/bits'
import { Companies, CompanyPage } from './ui/Companies'
import { Home } from './ui/Home'
import { LeftOut } from './ui/Mail'
import { NeedsYou } from './ui/NeedsYou'
import { Settings } from './ui/Settings'
import { SignIn } from './ui/SignIn'
import { Stats } from './ui/Stats'

type Auth = { signed_in: boolean; set_up: boolean }

export function App() {
  const [auth, setAuth] = useState<Auth | null>(null)
  const [down, setDown] = useState<string | null>(null)
  const check = useCallback(() => {
    api<Auth>('GET', '/api/auth/status')
      .then((a) => {
        setAuth(a)
        setDown(null)
      })
      .catch((e: Error) => setDown(e.message))
  }, [])
  useEffect(() => {
    check()
    whenSignedOut(() => setAuth((a) => (a ? { ...a, signed_in: false } : a)))
  }, [check])

  if (down) {
    return (
      <div className="shell">
        <div className="center">
          <div className="signin">
            <h1 className="display">Callback</h1>
            <p className="error">{down}</p>
            <button className="btn" onClick={check}>
              Try again
            </button>
          </div>
        </div>
      </div>
    )
  }
  if (!auth) return <div className="shell" />
  if (!auth.signed_in) {
    return (
      <div className="shell">
        <SignIn
          setUp={auth.set_up}
          onIn={() => {
            setAuth({ signed_in: true, set_up: true })
            changed()
          }}
        />
      </div>
    )
  }
  return (
    <Signed
      onSignOut={async () => {
        await api('POST', '/api/auth/logout').catch(() => {})
        setAuth({ signed_in: false, set_up: true })
        go('/', true)
      }}
    />
  )
}

const tabs = [
  { path: '/', label: 'Home' },
  { path: '/companies', label: 'Companies' },
  { path: '/needs-you', label: 'Needs you' },
  { path: '/stats', label: 'Stats' },
]

function Signed({ onSignOut }: { onSignOut: () => void }) {
  const full = usePath()
  const [path, search] = full.split('?')
  const query = useMemo(() => new URLSearchParams(search ?? ''), [search])
  const [adding, setAdding] = useState(false)
  const { data: d } = useData<Dashboard>('/api/dashboard')

  let page: React.ReactNode
  let m: RegExpMatchArray | null
  if (path === '/') page = <Home query={query} />
  else if (path === '/companies') page = <Companies />
  else if ((m = path.match(/^\/companies\/(\d+)$/))) page = <CompanyPage id={Number(m[1])} />
  else if (path === '/applications') page = <Applications query={query} />
  else if ((m = path.match(/^\/applications\/(\d+)$/))) page = <ApplicationPage id={Number(m[1])} />
  else if (path === '/needs-you') page = <NeedsYou />
  else if (path === '/left-out') page = <LeftOut />
  else if (path === '/stats') page = <Stats />
  else if (path === '/settings') page = <Settings onSignOut={onSignOut} />
  else page = <p className="muted">Nothing here.</p>

  const current =
    tabs.find((t) => (t.path === '/' ? path === '/' : path.startsWith(t.path)))?.path ??
    (path.startsWith('/applications') ? '/companies' : path === '/left-out' ? '/needs-you' : '')
  const today = new Date().toLocaleDateString('en-IN', { weekday: 'short', day: 'numeric', month: 'short', timeZone: 'Asia/Kolkata' })

  return (
    <div className="shell">
      <header className="top">
        <div className="left">
          <button className="brand" onClick={() => go('/')}>
            Callback
          </button>
          <span className="mono">{today}</span>
        </div>
        <button className="iconbtn" onClick={() => go('/settings')} aria-label="Settings">
          <Icon name="gear" />
        </button>
      </header>
      <main>{page}</main>
      <nav className="dock" aria-label="Main">
        <div className="tabbar">
          {tabs.map((t) => (
            <button key={t.path} aria-current={current === t.path ? 'page' : undefined} onClick={() => go(t.path)}>
              {t.label}
              {t.path === '/needs-you' && d && d.questions > 0 && (
                <span className="badge" aria-label={`${d.questions} waiting`}>
                  {d.questions}
                </span>
              )}
            </button>
          ))}
        </div>
        <button className="fab" onClick={() => setAdding(true)} aria-label="Add an application">
          <Icon name="plus" />
        </button>
      </nav>
      {adding && <AppForm onClose={() => setAdding(false)} />}
    </div>
  )
}
