import { useSyncExternalStore } from 'react'

function media(query: string) {
  const m = window.matchMedia(query)
  const subscribe = (f: () => void) => {
    m.addEventListener('change', f)
    return () => m.removeEventListener('change', f)
  }
  return () => useSyncExternalStore(subscribe, () => m.matches)
}

/** Room for a to-do beside the list. The same width is in index.css. */
export const useWide = media('(min-width: 900px)')
