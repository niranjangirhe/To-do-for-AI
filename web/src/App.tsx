import { useEffect, useState } from 'react'
import { Link, Route, Switch, useLocation, useSearch } from 'wouter'
import { api } from './api'
import { SignedOut } from './bits'
import { ItemList } from './ItemList'
import { ItemPage } from './ItemPage'
import { isSignedOut, LiveProvider, useLive, useLoad } from './live'
import { Sidebar } from './Sidebar'

export default function App() {
  // Check the session once before opening the live stream.
  const me = useLoad(() => api<{ author: { name: string } }>('/me'), [])
  if (isSignedOut(me.error)) return <SignedOut />
  if (!me.data) return me.error ? <p className="error page-error">{me.error.message}</p> : null

  return (
    <LiveProvider>
      <div className="app">
        <TopBar user={me.data.author.name} />
        <Sidebar />
        <main>
          <Switch>
            <Route path="/items/:id">{(p) => <ItemPage id={p.id} />}</Route>
            <Route path="/">
              <ItemList />
            </Route>
            <Route>
              <p className="muted">
                Page not found. <Link href="/">Back to all items</Link>
              </p>
            </Route>
          </Switch>
        </main>
      </div>
    </LiveProvider>
  )
}

function TopBar({ user }: { user: string }) {
  const { state } = useLive()
  const [location, navigate] = useLocation()
  const search = useSearch()
  const [q, setQ] = useState(() => new URLSearchParams(search).get('q') ?? '')

  // Debounced search: updates ?q= on the list page.
  useEffect(() => {
    const current = new URLSearchParams(search).get('q') ?? ''
    if (q === current) return
    const t = window.setTimeout(() => {
      const p = new URLSearchParams(location === '/' ? search : '')
      if (q) p.set('q', q)
      else p.delete('q')
      navigate('/?' + p.toString())
    }, 250)
    return () => window.clearTimeout(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q])

  return (
    <header className="topbar">
      <Link href="/" className="brand">
        <img src="/favicon.svg" alt="" width={22} height={22} />
        To-do for AI
      </Link>
      <input
        type="search"
        placeholder="Search items…"
        value={q}
        onChange={(e) => setQ(e.target.value)}
        aria-label="Search items"
      />
      <span className={`live live-${state}`} title={state === 'live' ? 'Updates appear as they happen' : 'Reconnecting…'}>
        ● {state === 'live' ? 'live' : state === 'connecting' ? 'connecting' : 'reconnecting'}
      </span>
      <span className="muted small">{user}</span>
    </header>
  )
}
