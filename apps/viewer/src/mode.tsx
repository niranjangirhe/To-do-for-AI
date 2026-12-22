// Simple vs advanced view. Simple is the default: a plain to-do list.
// Advanced shows everything (ids, agents, context history, timeline).
// The choice is remembered in this browser.

import { createContext, useContext, useState, type ReactNode } from 'react'

export type ViewMode = 'simple' | 'advanced'

const KEY = 'todo.viewMode'

function stored(): ViewMode {
  try {
    return localStorage.getItem(KEY) === 'advanced' ? 'advanced' : 'simple'
  } catch {
    return 'simple'
  }
}

const ModeContext = createContext<{ mode: ViewMode; setMode: (m: ViewMode) => void }>({
  mode: 'simple',
  setMode: () => {},
})

export function ModeProvider({ children }: { children: ReactNode }) {
  const [mode, set] = useState<ViewMode>(stored)
  const setMode = (m: ViewMode) => {
    set(m)
    try {
      localStorage.setItem(KEY, m)
    } catch {
      // private mode: keep it for this visit only
    }
  }
  return <ModeContext.Provider value={{ mode, setMode }}>{children}</ModeContext.Provider>
}

export const useMode = () => useContext(ModeContext)
export const useAdvanced = () => useContext(ModeContext).mode === 'advanced'
