import { useEffect, useSyncExternalStore } from 'react'

/**
 * A very small router. The site has a handful of pages, and each also exists
 * as a real file (see vite.config.ts), so links work with or without it. This
 * only makes moving between pages instant.
 */
const BASE = import.meta.env.BASE_URL
const CHANGE = 'todo-for-ai:navigate'

/** The page's path without the site's base: "" for home, "guides/first-to-do/". */
export function currentPath(): string {
  const path = window.location.pathname
  const rest = path.startsWith(BASE) ? path.slice(BASE.length) : path.replace(/^\//, '')
  return rest.replace(/index\.html$/, '')
}

function subscribe(onChange: () => void) {
  window.addEventListener('popstate', onChange)
  window.addEventListener(CHANGE, onChange)
  return () => {
    window.removeEventListener('popstate', onChange)
    window.removeEventListener(CHANGE, onChange)
  }
}

export function usePath(): string {
  return useSyncExternalStore(subscribe, currentPath)
}

/** A site address for `to`: "" is home, "#download" a place on home, "guides/" a page. */
export function href(to: string): string {
  return BASE + to
}

function scrollToHash(hash: string) {
  const target = hash && document.getElementById(decodeURIComponent(hash.slice(1)))
  if (target) target.scrollIntoView({ behavior: 'instant' })
  else window.scrollTo({ top: 0, behavior: 'instant' })
}

/** How many times a link has taken the visitor to another page. */
let navigations = 0

/**
 * After a link to another page, start at that page's top, or at the place the
 * link named. Going back or forward is left alone: the browser returns to
 * where the visitor was.
 */
export function useScrollOnNavigate() {
  const count = useSyncExternalStore(subscribe, () => navigations)
  useEffect(() => {
    // The first time, only a page opened at "#download" has somewhere to go.
    if (count > 0 || window.location.hash) scrollToHash(window.location.hash)
  }, [count])
}

/** Goes to another page of the site without loading it again. */
export function navigate(to: string) {
  navigations += 1
  window.history.pushState(null, '', href(to))
  window.dispatchEvent(new Event(CHANGE))
}
