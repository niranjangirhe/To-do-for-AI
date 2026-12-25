// The connection to the server: live updates, and what to do when it's gone.
//
// One EventSource for the whole page. Every change bumps a counter and the
// data hooks refetch when it moves. So does reconnecting, coming back to the
// window (another computer's changes to a shared database raise no event
// here while the database sleeps) and the retry after a failed load.

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'
import { isDown, SignedOutError, type ChangeEvent } from './api'

/** Why the page may be out of date. */
export type Problem = 'stopped' | 'database' | 'signed-out'

interface Live {
  /** Listening for changes right now. */
  live: boolean
  problem?: Problem
  /** When the page last matched the server. */
  asOf: Date
  /** Increases whenever data should be fetched again. */
  tick: number
  /** Increases when the state of syncing may have changed (Sync.tsx). */
  syncTick: number
  /** Item ids changed in the last few seconds, for highlighting. */
  fresh: Set<string>
  refresh: () => void
  /** Data hooks and changes tell how a request went. */
  report: (e?: Error) => void
}

const LiveContext = createContext<Live>({
  live: false,
  asOf: new Date(),
  tick: 0,
  syncTick: 0,
  fresh: new Set(),
  refresh: () => {},
  report: () => {},
})

export const useLive = () => useContext(LiveContext)

const FRESH_MS = 3000
const backoff = (failures: number) => Math.min(15_000, 1000 * 2 ** failures)

export function LiveProvider({ children }: { children: ReactNode }) {
  const [live, setLive] = useState(false)
  const [down, setDown] = useState(false) // the event stream
  const [failed, setFailed] = useState<Problem>() // the last request
  const [asOf, setAsOf] = useState(() => new Date())
  const [tick, setTick] = useState(0)
  const [syncTick, setSyncTick] = useState(0)
  const [fresh, setFresh] = useState<Set<string>>(new Set())
  const failures = useRef(0)
  const reconnect = useRef(() => {})

  const refresh = useCallback(() => {
    setTick((t) => t + 1)
    reconnect.current()
  }, [])

  const report = useCallback((e?: Error) => {
    if (!e) {
      failures.current = 0
      setFailed(undefined)
      setAsOf(new Date())
    } else if (e instanceof SignedOutError) setFailed('signed-out')
    else if (isDown(e)) {
      failures.current++
      setFailed('status' in e ? 'database' : 'stopped')
    }
  }, [])

  // Try again by itself after a failed load. A hidden tab waits until it's
  // looked at (see onVisible), so it doesn't keep an online database awake.
  useEffect(() => {
    if (!failed || failed === 'signed-out') return
    const t = window.setTimeout(() => !document.hidden && setTick((n) => n + 1), backoff(failures.current))
    return () => window.clearTimeout(t)
  }, [failed, tick])

  useEffect(() => {
    let es: EventSource | undefined
    let retry = 0
    let attempts = 0
    let missed = false
    let bump = 0
    let hide = 0
    let lastBump = Date.now()
    const timers = new Map<string, number>()

    // Agents often make several changes at once: fetch once for all of them.
    const bumpSoon = (ms: number) => {
      window.clearTimeout(bump)
      bump = window.setTimeout(() => {
        lastBump = Date.now()
        setTick((t) => t + 1)
      }, ms)
    }

    const connect = () => {
      window.clearTimeout(retry)
      es?.close()
      const s = (es = new EventSource('/api/v1/events'))
      s.onopen = () => {
        attempts = 0
        setLive(true)
        setDown(false)
        if (missed) bumpSoon(0) // catch up on what we missed
        missed = false
      }
      // Browsers differ in when they reconnect by themselves, so do it here.
      s.onerror = () => {
        s.close()
        es = undefined
        missed = true
        setLive(false)
        setDown(true)
        retry = window.setTimeout(connect, backoff(attempts++))
      }
      s.addEventListener('change', (msg) => {
        const { type, item_id: id } = JSON.parse((msg as MessageEvent).data) as ChangeEvent
        if (type === 'sync.changed') return setSyncTick((t) => t + 1)
        bumpSoon(80)
        if (!id) return
        setFresh((f) => new Set(f).add(id))
        window.clearTimeout(timers.get(id))
        timers.set(
          id,
          window.setTimeout(() => {
            setFresh((f) => {
              const n = new Set(f)
              n.delete(id)
              return n
            })
          }, FRESH_MS),
        )
      })
    }
    reconnect.current = () => {
      if (!es) connect()
    }

    // A browser allows about six connections to one address over plain http,
    // shared by all tabs. Hidden tabs let go of theirs, or the seventh tab
    // would never load.
    const onVisible = () => {
      window.clearTimeout(hide)
      if (document.hidden) {
        hide = window.setTimeout(() => {
          window.clearTimeout(retry)
          es?.close()
          es = undefined
          missed = true
        }, 5000)
      } else if (!es) connect()
      else onFocus()
    }
    const onFocus = () => {
      if (Date.now() - lastBump > 1000) bumpSoon(0)
    }

    if (!document.hidden) connect()
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', onFocus)
    window.addEventListener('online', onFocus)
    return () => {
      es?.close()
      window.clearTimeout(retry)
      window.clearTimeout(bump)
      window.clearTimeout(hide)
      timers.forEach((t) => window.clearTimeout(t))
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', onFocus)
      window.removeEventListener('online', onFocus)
    }
  }, [])

  // A restart takes a moment: don't raise an alarm for a short gap.
  const [settledDown, setSettledDown] = useState(false)
  useEffect(() => {
    if (!down) return setSettledDown(false)
    const t = window.setTimeout(() => setSettledDown(true), 2500)
    return () => window.clearTimeout(t)
  }, [down])

  const problem = failed ?? (settledDown ? 'stopped' : undefined)
  const value = useMemo(
    () => ({ live, problem, asOf, tick, syncTick, fresh, refresh, report }),
    [live, problem, asOf, tick, syncTick, fresh, refresh, report],
  )
  return <LiveContext.Provider value={value}>{children}</LiveContext.Provider>
}

export interface Loaded<T> {
  data?: T
  error?: Error
}

// What was fetched last, by key: going back shows it at once.
const cache = new Map<string, unknown>()
const CACHE_MAX = 200

function remember(key: string, data: unknown) {
  cache.delete(key)
  cache.set(key, data)
  if (cache.size > CACHE_MAX) cache.delete(cache.keys().next().value!)
}

/**
 * Fetches with `load`, again for every new `key` and whenever something
 * changed. Shows what it had while fetching, so live updates don't flicker,
 * and never runs two fetches for the same key at once: changes that arrive
 * during a long fetch cause one more after it. A null key fetches nothing.
 */
export function useQuery<T>(key: string | null, load: (onPart: (d: T) => void) => Promise<T>): Loaded<T> {
  const { tick, report } = useLive()
  const [, render] = useState(0)
  const error = useRef<{ key: string; error: Error }>(undefined)
  const running = useRef<string>(undefined)
  const again = useRef(false)
  const current = useRef<string>(undefined)
  const latest = useRef(load)
  useEffect(() => {
    latest.current = load
  })

  useEffect(() => {
    current.current = key ?? undefined
    if (key === null) return
    if (running.current === key) {
      again.current = true
      return
    }
    const run = async () => {
      running.current = key
      again.current = false
      const show = () => current.current === key && render((n) => n + 1)
      let failed: Error | undefined
      try {
        const data = await latest.current((part) => {
          if (cache.has(key)) return // only while there's nothing to show yet
          partial.set(key, part)
          show()
        })
        remember(key, data)
      } catch (e) {
        failed = e as Error
      }
      partial.delete(key)
      if (running.current === key) running.current = undefined
      if (current.current !== key) return
      error.current = failed && { key, error: failed }
      report(failed)
      show()
      if (again.current) void run()
    }
    void run()
  }, [key, tick, report])
  // Leaving the page: late answers have nothing to update.
  useEffect(
    () => () => {
      current.current = undefined
      running.current = undefined
    },
    [],
  )

  if (key === null) return {}
  return {
    data: (cache.get(key) ?? partial.get(key)) as T | undefined,
    error: error.current?.key === key ? error.current.error : undefined,
  }
}

const partial = new Map<string, unknown>()

/** Something already fetched under `key`, if any. */
export const cached = <T,>(key: string) => cache.get(key) as T | undefined

/** Re-renders now and then so "5 min ago" stays true. */
export function useClock() {
  const [, set] = useState(0)
  useEffect(() => {
    const t = window.setInterval(() => set((n) => n + 1), 30_000)
    return () => window.clearInterval(t)
  }, [])
}
