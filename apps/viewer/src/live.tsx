// Live updates: one EventSource for the whole page. Every change bumps a
// counter; data hooks refetch when it changes. Reconnects bump it too, so
// nothing missed while disconnected stays stale.

import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { SignedOutError, type ChangeEvent } from './api'

export type LiveState = 'connecting' | 'live' | 'offline'

interface Live {
  state: LiveState
  /** Increases on every change (and on reconnect). */
  tick: number
  /** Item ids changed in the last few seconds, for highlighting. */
  fresh: Set<string>
  last?: ChangeEvent
}

const LiveContext = createContext<Live>({ state: 'connecting', tick: 0, fresh: new Set() })

export function LiveProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<LiveState>('connecting')
  const [tick, setTick] = useState(0)
  const [fresh, setFresh] = useState<Set<string>>(new Set())
  const [last, setLast] = useState<ChangeEvent>()
  const timers = useRef(new Map<string, number>())

  useEffect(() => {
    const es = new EventSource('/api/v1/events')
    let wasOffline = false
    es.onopen = () => {
      setState('live')
      if (wasOffline) setTick((t) => t + 1) // catch up on what we missed
      wasOffline = false
    }
    es.onerror = () => {
      setState('offline')
      wasOffline = true
    }
    es.addEventListener('change', (msg) => {
      const e = JSON.parse((msg as MessageEvent).data) as ChangeEvent
      setLast(e)
      setTick((t) => t + 1)
      const id = e.item_id
      if (id) {
        setFresh((s) => new Set(s).add(id))
        window.clearTimeout(timers.current.get(id))
        timers.current.set(
          id,
          window.setTimeout(() => {
            setFresh((s) => {
              const n = new Set(s)
              n.delete(id)
              return n
            })
          }, 4000),
        )
      }
    })
    const t = timers.current
    return () => {
      es.close()
      t.forEach((h) => window.clearTimeout(h))
    }
  }, [])

  return <LiveContext.Provider value={{ state, tick, fresh, last }}>{children}</LiveContext.Provider>
}

export const useLive = () => useContext(LiveContext)

export interface Loaded<T> {
  data?: T
  error?: Error
  loading: boolean
}

/**
 * Fetches with `load`, and again whenever `deps` change or a live change
 * arrives. Keeps showing the previous data while refetching, so live
 * updates don't flicker.
 */
export function useLoad<T>(load: () => Promise<T>, deps: unknown[]): Loaded<T> {
  const { tick } = useLive()
  const [res, setRes] = useState<Loaded<T>>({ loading: true })
  useEffect(() => {
    let cancelled = false
    setRes((r) => ({ ...r, loading: true }))
    load().then(
      (data) => !cancelled && setRes({ data, loading: false }),
      (error: Error) => !cancelled && setRes((r) => ({ data: r.data, error, loading: false })),
    )
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])
  return res
}

export const isSignedOut = (e?: Error): boolean => e instanceof SignedOutError
