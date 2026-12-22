// Light, dark, or whatever the system uses (the default). The choice is
// remembered in this browser. public/theme.js applies it before first paint.

import { useSyncExternalStore } from 'react'

export type Theme = 'system' | 'light' | 'dark'

export const themes: { key: Theme; label: string }[] = [
  { key: 'system', label: 'Same as this device' },
  { key: 'light', label: 'Light' },
  { key: 'dark', label: 'Dark' },
]

const KEY = 'todo.theme'
const system = window.matchMedia('(prefers-color-scheme: dark)')
const listeners = new Set<() => void>()
let theme: Theme = read()

function read(): Theme {
  try {
    const v = localStorage.getItem(KEY)
    return v === 'light' || v === 'dark' ? v : 'system'
  } catch {
    return 'system'
  }
}

function apply() {
  const dark = theme === 'dark' || (theme === 'system' && system.matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  document.querySelector('meta[name=theme-color]')?.setAttribute('content', dark ? '#1b1a17' : '#fbf8f1')
  listeners.forEach((f) => f())
}

system.addEventListener('change', apply)
// Another tab changed it.
window.addEventListener('storage', (e) => {
  if (e.key !== KEY) return
  theme = read()
  apply()
})
apply()

export function setTheme(t: Theme) {
  theme = t
  try {
    if (t === 'system') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, t)
  } catch {
    // private mode: keep it for this visit only
  }
  apply()
}

export const useTheme = () =>
  useSyncExternalStore(
    (f) => {
      listeners.add(f)
      return () => listeners.delete(f)
    },
    () => theme,
  )
