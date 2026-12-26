import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { Link } from 'wouter'
import { ActionsProvider, useActions } from './actions'
import { getMe, isDown, SignedOutError } from './api'
import { Dialog, Menu, Notice, SignedOut, Toasts } from './bits'
import { CopyByHand, DeleteItem, EditItem, NewItem } from './Forms'
import { focusCard } from './focus'
import { clockTime } from './format'
import { Icon } from './icons'
import { ItemView } from './ItemView'
import { commandK, isMac, setLetters, useKeys, useLetters } from './keys'
import { downWords, List } from './List'
import { cached, LiveProvider, useLive } from './live'
import { Palette } from './Palette'
import { SyncBanner, SyncDialog } from './Sync'
import { setTheme, themes, useTheme } from './theme'
import { placeLabel, usePlace } from './urls'
import { useWide } from './wide'
import type { Item, ItemSummary, Status } from './api'

/** Checks who we are before anything else, and again until it works. */
export default function App() {
  const [me, setMe] = useState<string>()
  const [error, setError] = useState<Error>()
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    if (me !== undefined) return
    let stale = false
    getMe().then(
      (name) => !stale && setMe(name),
      (e: Error) => !stale && setError(e),
    )
    return () => {
      stale = true
    }
  }, [me, attempt])

  useEffect(() => {
    if (me !== undefined || !error) return
    const again = () => setAttempt((n) => n + 1)
    // Signed in from another tab, or the server is back.
    window.addEventListener('focus', again)
    const t = isDown(error) ? window.setTimeout(again, 3000) : 0
    return () => {
      window.removeEventListener('focus', again)
      window.clearTimeout(t)
    }
  }, [me, error, attempt])

  if (me === undefined) {
    if (error instanceof SignedOutError) return <SignedOut />
    if (!error) return null
    const w = downWords('status' in error ? 'database' : 'stopped')
    return (
      <main className="alone">
        <Notice icon={w.icon} title={w.title}>
          <p>{w.text}</p>
          <button type="button" className="button primary" onClick={() => setAttempt((n) => n + 1)}>
            Try again
          </button>
        </Notice>
      </main>
    )
  }
  return (
    <LiveProvider>
      <ActionsProvider me={me}>
        <Toasts />
        <Page />
        <Overlays />
      </ActionsProvider>
    </LiveProvider>
  )
}

function Page() {
  const { place, list, navigate } = usePlace()
  const { show, tick, copyPrompt, toast, statusOf } = useActions()
  const wide = useWide()
  const { item } = place
  const label = placeLabel(place)
  const alone = !!item && (!wide || place.full)
  useScroll(list, alone)
  useSteadyList(wide && !place.full ? item : undefined)

  useEffect(() => {
    if (!item) document.title = `${label} · To-do for AI`
  }, [item, label])

  /** The open to-do, or the one the keyboard is on. */
  const subject = () => {
    const id = item ?? document.activeElement?.closest('[data-id]')?.getAttribute('data-id')
    if (!id) return
    const it = cached<Item>('item' + id) ?? { id, ...rowOnScreen(id) }
    const status = statusOf(it)
    return status === 'deleted' ? undefined : { id, title: it.title, status }
  }
  const act = (f: (it: NonNullable<ReturnType<typeof subject>>) => void) => () => {
    const it = subject()
    if (it) f(it)
  }
  useKeys({
    palette: () => show({ kind: 'palette' }),
    undo: () => {
      if (!toast?.action?.undo) return false
      toast.action.run()
      return true
    },
    letters: {
      n: () => show({ kind: 'new' }),
      c: act((it) => copyPrompt(it.id)),
      e: act(tick),
      '/': () => show({ kind: 'palette' }),
      '?': () => show({ kind: 'keys' }),
      Escape: () => {
        if (!item || alone) return
        navigate(list)
        focusCard(item)
      },
    },
  })

  return (
    <div className={alone ? 'app has-page' : item ? 'app has-item' : 'app'}>
      <Header />
      <Banner />
      <SyncBanner />
      {place.known ? (
        <main className="columns">
          {/* Stays in place while a to-do covers it, so it keeps its state. */}
          <div className="list-column" hidden={alone}>
            <List />
          </div>
          {item && <ItemView key={item} id={item} beside={!alone} />}
        </main>
      ) : (
        <main className="alone">
          <Notice icon="info" title="There’s nothing at this address">
            <Link className="button" href="/">
              Go to your list
            </Link>
          </Notice>
        </main>
      )}
      {!alone && (
        <button type="button" className="button primary add phone-only" onClick={() => show({ kind: 'new' })}>
          <Icon name="plus" weight={2.2} />
          New to-do
        </button>
      )}
    </div>
  )
}

/** Enough of a row to act on it when only the list has it. */
function rowOnScreen(id: string): Pick<ItemSummary, 'title' | 'status' | 'updated_at'> {
  const li = document.querySelector(`[data-id="${CSS.escape(id)}"]`)
  return {
    title: li?.querySelector('.card-link')?.textContent ?? id,
    status: (li?.getAttribute('data-status') as Status) ?? 'open',
    updated_at: new Date().toISOString(),
  }
}

/**
 * The page scrolls, not a box in it, so phones and browsers behave as people
 * expect. The place in each list is remembered: for coming back from a to-do
 * shown as a page, for Back, and for a reload.
 */
function useScroll(list: string, alone: boolean) {
  const back = useRef(true) // the first load counts: it may be a reload
  const key = 'todo.scroll.' + list
  const shown = useRef<string>(undefined)

  useLayoutEffect(() => {
    history.scrollRestoration = 'manual'
    const pop = () => {
      back.current = true
    }
    window.addEventListener('popstate', pop)
    return () => window.removeEventListener('popstate', pop)
  }, [])

  useLayoutEffect(() => {
    const now = alone ? '' : key
    const before = shown.current
    shown.current = now
    const wasBack = back.current
    back.current = false
    if (before === now) return
    // From a to-do's page back to its list, or Back: where it was. Else the top.
    let y = 0
    try {
      if (!alone && (wasBack || before === '')) y = Number(sessionStorage.getItem(key)) || 0
    } catch {
      // private mode
    }
    window.scrollTo(0, y)
    if (alone) return

    // The list may still be loading: keep trying until it's tall enough.
    let settled = y === 0 || Math.abs(window.scrollY - y) < 2
    const grow = new ResizeObserver(() => {
      if (settled) return
      window.scrollTo(0, y)
      settled = Math.abs(window.scrollY - y) < 2
    })
    grow.observe(document.body)
    const stop = () => {
      settled = true
    }
    const save = () => {
      if (!settled) return
      try {
        sessionStorage.setItem(key, String(Math.round(window.scrollY)))
      } catch {
        // private mode
      }
    }
    window.addEventListener('wheel', stop, { passive: true })
    window.addEventListener('touchmove', stop, { passive: true })
    window.addEventListener('scroll', save, { passive: true })
    return () => {
      grow.disconnect()
      window.removeEventListener('wheel', stop)
      window.removeEventListener('touchmove', stop)
      window.removeEventListener('scroll', save)
    }
  }, [key, alone])
}

/**
 * The list gets narrower when a to-do opens beside it, so titles wrap and
 * everything below moves. Keeps the card someone clicked (or the first one in
 * view) where it was. Chrome does this by itself, Safari doesn't.
 */
function useSteadyList(open: string | undefined) {
  const before = useRef<{ open?: string; card?: Element; top: number }>({ top: 0 })
  // Measured before React changes the page, so during the render.
  const was = before.current
  if (was.open !== open) {
    const cards = [...document.querySelectorAll('.cards > .card')]
    const card =
      cards.find((c) => c.getAttribute('data-id') === (open ?? was.open)) ??
      cards.find((c) => c.getBoundingClientRect().top > 60)
    before.current = { open, card, top: card?.getBoundingClientRect().top ?? 0 }
  }
  useLayoutEffect(() => {
    const { card, top } = before.current
    if (!card?.isConnected || top < 0 || top > window.innerHeight) return
    const moved = card.getBoundingClientRect().top - top
    if (Math.abs(moved) > 1) window.scrollBy(0, moved)
  }, [open])
}

function Header() {
  const { show } = useActions()
  const { live, problem } = useLive()
  const theme = useTheme()
  const state = problem ? 'Not connected' : live ? 'Connected: changes show up by themselves' : 'Connecting'
  return (
    <header className="top">
      <Link href="/" className="brand">
        <svg aria-hidden="true" width="26" height="26" viewBox="0 0 64 64">
          <rect x="6" y="6" width="52" height="52" rx="12" fill="#fffdf8" stroke="#26231f" strokeWidth="4" />
          <path
            d="M18 33l9 9 19-21"
            fill="none"
            stroke="#3f9d6c"
            strokeWidth="7"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
        To-do for AI
        <span className={problem ? 'dot dot-down' : live ? 'dot dot-live' : 'dot'} title={state}>
          <span className="offscreen">{state}</span>
        </span>
      </Link>
      <button type="button" className="search" aria-keyshortcuts={isMac ? 'Meta+K' : 'Control+K'} onClick={() => show({ kind: 'palette' })}>
        <Icon name="search" />
        <span className="clip">Search or run a command</span>
        <span className="small">{commandK}</span>
      </button>
      <button type="button" className="button primary" onClick={() => show({ kind: 'new' })}>
        <Icon name="plus" weight={2.2} />
        New to-do
      </button>
      <Menu
        label="Theme"
        className="button square"
        entries={themes.map((t) => ({
          label: t.label,
          kind: 'radio',
          checked: theme === t.key,
          run: () => setTheme(t.key),
        }))}
      >
        <Icon name="sun" size={18} />
      </Menu>
    </header>
  )
}

/** Says so when what's on screen may be old. */
function Banner() {
  const { problem, asOf, refresh } = useLive()
  if (!problem) return null
  const w = downWords(problem)
  return (
    <div className="banner" role="status">
      <Icon name={problem === 'signed-out' ? 'lock' : w.icon} />
      <p>
        {problem === 'signed-out' ? (
          <>
            <strong>You’re signed out.</strong> Open the list from the To-do for AI app, or run <code>todo open</code>,
            then come back here.
          </>
        ) : (
          <>
            <strong>{w.title}.</strong> You’re seeing the last copy from {clockTime(asOf)}. {w.text}
          </>
        )}
      </p>
      <button type="button" className="button" onClick={refresh}>
        Try again
      </button>
    </div>
  )
}

function Overlays() {
  const { overlay } = useActions()
  switch (overlay?.kind) {
    case 'new':
      return <NewItem title={overlay.title} projectId={overlay.projectId} />
    case 'edit':
      return <EditItem key={overlay.id} id={overlay.id} />
    case 'delete':
      return <DeleteItem item={overlay.item} />
    case 'copy':
      return <CopyByHand text={overlay.text} />
    case 'palette':
      return <Palette />
    case 'sync':
      return <SyncDialog />
    case 'keys':
      return <KeysHelp />
    default:
      return null
  }
}

function KeysHelp() {
  const { show } = useActions()
  const letters = useLetters()
  const rows: [string, string, boolean][] = [
    ['Search or run a command', commandK, true],
    ['New to-do', 'N', false],
    ['Copy the start prompt', 'C', false],
    ['Mark as done', 'E', false],
    ['Undo, while it’s offered', isMac ? '⌘Z' : 'Ctrl Z', true],
    ['Close the to-do', 'Esc', true],
    ['Show this', '?', false],
  ]
  return (
    <Dialog label="Keyboard shortcuts" onClose={() => show(undefined)}>
      <div className="form">
        <div className="form-body">
          <h2>Keyboard shortcuts</h2>
          <dl className="keys">
            {rows.map(([what, key, always]) => (
              <div key={what} style={{ '--on': always || letters ? 1 : 0.45 } as CSSProperties}>
                <dt>{what}</dt>
                <dd>
                  <kbd>{key}</kbd>
                </dd>
              </div>
            ))}
          </dl>
          <p className="muted">Copy and done work on the open to-do, or on the card you’re on.</p>
          <label className="switch">
            <input type="checkbox" checked={letters} onChange={(e) => setLetters(e.target.checked)} />
            Use the single letters
          </label>
        </div>
        <div className="form-buttons">
          <button type="button" className="button primary" data-first onClick={() => show(undefined)}>
            Done
          </button>
        </div>
      </div>
    </Dialog>
  )
}

