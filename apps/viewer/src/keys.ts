// Shortcuts. The single letters can be switched off: they get in the way of
// people who speak to their computer or type by accident (WCAG 2.1.4).

import { useEffect, useRef, useSyncExternalStore } from 'react'

const KEY = 'todo.keys'
const listeners = new Set<() => void>()
let on = (() => {
  try {
    return localStorage.getItem(KEY) !== 'off'
  } catch {
    return true
  }
})()

export function setLetters(v: boolean) {
  on = v
  try {
    if (v) localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, 'off')
  } catch {
    // private mode: for this visit only
  }
  listeners.forEach((f) => f())
}

export const useLetters = () =>
  useSyncExternalStore(
    (f) => {
      listeners.add(f)
      return () => listeners.delete(f)
    },
    () => on,
  )

export const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent)
export const commandK = isMac ? '⌘K' : 'Ctrl K'

const typing = (t: EventTarget | null) =>
  t instanceof HTMLElement && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))

export interface Keys {
  palette: () => void
  /** Returns whether there was something to undo. */
  undo: () => boolean
  letters: Record<string, () => void>
}

export function useKeys(keys: Keys) {
  const latest = useRef(keys)
  useEffect(() => {
    latest.current = keys
  })
  useEffect(() => {
    const down = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing) return
      const command = (isMac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey) && !e.altKey && !e.shiftKey
      const key = e.key.length === 1 ? e.key.toLowerCase() : e.key
      if (command && key === 'k') {
        e.preventDefault()
        if (!e.repeat) latest.current.palette()
        return
      }
      if (document.querySelector('dialog[open], .menu-list') || typing(e.target)) return
      if (command && key === 'z') {
        if (latest.current.undo()) e.preventDefault()
        return
      }
      if (e.metaKey || e.ctrlKey || e.altKey || e.repeat) return
      const run = latest.current.letters[key]
      if (!run || (!on && key !== 'Escape')) return
      e.preventDefault()
      run()
    }
    window.addEventListener('keydown', down)
    return () => window.removeEventListener('keydown', down)
  }, [])
}
