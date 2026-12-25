import { useEffect, useState } from 'react'

type Theme = 'light' | 'dark'

const PAPER: Record<Theme, string> = { light: '#fbf8f1', dark: '#1e1d1b' }

function apply(theme: Theme) {
  document.documentElement.dataset.theme = theme
  document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')?.setAttribute('content', PAPER[theme])
}

/**
 * The switch between the light and the dark page. The first theme comes from
 * the visitor's system (set in index.html before anything is drawn). A choice
 * made here is remembered; until then the page follows the system.
 */
export function ThemeSwitch() {
  const [theme, setTheme] = useState<Theme>(() =>
    document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light',
  )

  useEffect(() => {
    const system = window.matchMedia('(prefers-color-scheme: dark)')
    const follow = () => {
      let chosen: string | null = null
      try {
        chosen = localStorage.getItem('theme')
      } catch {
        // private windows may refuse storage: follow the system then
      }
      if (chosen === 'light' || chosen === 'dark') return
      const next = system.matches ? 'dark' : 'light'
      apply(next)
      setTheme(next)
    }
    system.addEventListener('change', follow)
    return () => system.removeEventListener('change', follow)
  }, [])

  const toggle = () => {
    const next = theme === 'dark' ? 'light' : 'dark'
    apply(next)
    setTheme(next)
    try {
      localStorage.setItem('theme', next)
    } catch {
      // not remembered, but it still switches
    }
  }

  return (
    <button
      type="button"
      className="theme-switch"
      onClick={toggle}
      aria-label={theme === 'dark' ? 'Switch to the light theme' : 'Switch to the dark theme'}
      title={theme === 'dark' ? 'Light theme' : 'Dark theme: dark grey, not black'}
    >
      <svg viewBox="0 0 24 24" aria-hidden="true">
        {theme === 'dark' ? (
          <>
            <circle cx="12" cy="12" r="4.2" />
            <path d="M12 2.8v2.4M12 18.8v2.4M2.8 12h2.4M18.8 12h2.4M5.5 5.5l1.7 1.7M16.8 16.8l1.7 1.7M5.5 18.5l1.7-1.7M16.8 7.2l1.7-1.7" />
          </>
        ) : (
          <path d="M19.5 14.2A8 8 0 0 1 9.8 4.5a8 8 0 1 0 9.7 9.7z" />
        )}
      </svg>
    </button>
  )
}
