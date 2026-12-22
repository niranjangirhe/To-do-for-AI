import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Icon, type IconName } from './icons'
import { useActions } from './actions'

/** Plain text with `inline code` shown as code. No other formatting, no HTML. */
export function Inline({ text }: { text: string }) {
  return (
    <>
      {text
        .split(/(`[^`\n]+`)/)
        .map((p, i) =>
          p.length > 2 && p.startsWith('`') && p.endsWith('`') ? <code key={i}>{p.slice(1, -1)}</code> : p,
        )}
    </>
  )
}

/** A whole screen (or column) that has only one thing to say. */
export function Notice({
  icon,
  title,
  down,
  children,
}: {
  icon: IconName
  title: string
  /** It's about the connection, so the banner needn't say it too. */
  down?: boolean
  children?: ReactNode
}) {
  return (
    <div className={down ? 'notice down' : 'notice'}>
      <Icon name={icon} size={38} weight={1.6} />
      <h2>{title}</h2>
      {children}
    </div>
  )
}

export function SignedOut() {
  return (
    <main className="alone">
      <Notice icon="lock" title="Open your list from To-do for AI">
        <p>
          For your security, this page only works after it’s opened from the app, or with <code>todo open</code> in a
          terminal. That signs this browser in.
        </p>
      </Notice>
    </main>
  )
}

/** Shows its children only if loading takes long enough to notice. */
export function Loading({ children }: { children: ReactNode }) {
  const [late, setLate] = useState(false)
  useEffect(() => {
    const t = window.setTimeout(() => setLate(true), 180)
    return () => window.clearTimeout(t)
  }, [])
  return (
    <div role="status">
      <span className="offscreen">Loading</span>
      {late && children}
    </div>
  )
}

export interface MenuEntry {
  label: string
  kind?: 'item' | 'radio' | 'check' | 'heading'
  icon?: IconName
  checked?: boolean
  hint?: string
  run?: () => void
}

/** A button that opens a menu. Arrow keys, Home, End, typing and Escape work. */
export function Menu({
  label,
  className,
  children,
  entries,
  footer,
}: {
  label: string
  className: string
  children: ReactNode
  entries: MenuEntry[]
  footer?: ReactNode
}) {
  const [open, setOpen] = useState(false)
  const id = useId()
  const box = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const items = () => [...(box.current?.querySelectorAll<HTMLElement>('[role^=menuitem]') ?? [])]

  useLayoutEffect(() => {
    if (!open) return
    const all = items()
    ;(all.find((e) => e.getAttribute('aria-checked') === 'true') ?? all[0])?.focus()
    const outside = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', outside)
    return () => document.removeEventListener('pointerdown', outside)
  }, [open])

  const close = () => {
    setOpen(false)
    button.current?.focus()
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (!open) return
    const all = items()
    const at = all.indexOf(document.activeElement as HTMLElement)
    const go = (i: number) => all[(i + all.length) % all.length]?.focus()
    if (e.key === 'Escape') close()
    else if (e.key === 'ArrowDown') go(at + 1)
    else if (e.key === 'ArrowUp') go(at - 1)
    else if (e.key === 'Home') go(0)
    else if (e.key === 'End') go(-1)
    else if (e.key === 'Tab') return setOpen(false)
    else if (e.key.length === 1 && e.key !== ' ' && !e.metaKey && !e.ctrlKey) {
      const k = e.key.toLowerCase()
      const next = [...all.slice(at + 1), ...all.slice(0, at + 1)]
      next.find((el) => el.textContent?.toLowerCase().startsWith(k))?.focus()
    } else return
    e.preventDefault()
    e.stopPropagation()
  }

  return (
    <div className="menu" ref={box} onKeyDown={onKeyDown}>
      <button
        ref={button}
        type="button"
        className={className}
        aria-label={label}
        title={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen((o) => !o)}
        onKeyDown={(e) => {
          if (open || e.key !== 'ArrowDown') return
          e.preventDefault()
          setOpen(true)
        }}
      >
        {children}
      </button>
      {open && (
        <div className="menu-list" role="menu" id={id} aria-label={label}>
          {entries.map((e, i) =>
            e.kind === 'heading' ? (
              <div key={i} className="menu-heading" role="presentation">
                {e.label}
              </div>
            ) : (
              <button
                key={i}
                type="button"
                tabIndex={-1}
                role={e.kind === 'radio' ? 'menuitemradio' : e.kind === 'check' ? 'menuitemcheckbox' : 'menuitem'}
                aria-checked={e.kind === 'radio' || e.kind === 'check' ? !!e.checked : undefined}
                onClick={() => {
                  close()
                  e.run?.()
                }}
              >
                <span className="menu-text">{e.label}</span>
                {e.checked && <Icon name="check" weight={2.2} />}
                {e.hint && <span className="muted small">{e.hint}</span>}
              </button>
            ),
          )}
          {footer && <div className="menu-footer">{footer}</div>}
        </div>
      )}
    </div>
  )
}

/**
 * A modal dialog. The browser keeps the focus inside and gives it back.
 * `onClose` runs for Escape and for clicks beside it, and may decline.
 */
export function Dialog({
  label,
  className = '',
  onClose,
  children,
}: {
  label: string
  className?: string
  onClose: () => void
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const pressed = useRef(false)
  useLayoutEffect(() => {
    const d = ref.current!
    const before = document.activeElement
    if (!d.open) d.showModal()
    // Otherwise it starts on the first control.
    d.querySelector<HTMLElement>('[data-first]')?.focus()
    return () => {
      d.close()
      if (before instanceof HTMLElement && before.isConnected) before.focus({ preventScroll: true })
    }
  }, [])
  return (
    <dialog
      ref={ref}
      className={className}
      aria-label={label}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      // Chrome skips "cancel" for a second Escape in a row; this one it can't.
      onKeyDown={(e) => {
        if (e.key !== 'Escape' || e.nativeEvent.isComposing) return
        e.preventDefault()
        onClose()
      }}
      // Only a click that also began on the backdrop: selecting text may end there.
      onPointerDown={(e) => (pressed.current = e.target === e.currentTarget)}
      onClick={(e) => {
        if (pressed.current && e.target === e.currentTarget) onClose()
      }}
    >
      {children}
    </dialog>
  )
}

const TOAST_MS = 6000

export function Toasts() {
  const { toast, closeToast } = useActions()
  const [held, setHeld] = useState(false) // someone is on it: don't take it away
  useEffect(() => {
    if (!toast || held) return
    const t = window.setTimeout(closeToast, TOAST_MS)
    return () => window.clearTimeout(t)
  }, [toast, held, closeToast])
  useEffect(() => {
    if (!toast) setHeld(false)
  }, [toast])

  return (
    <div className="toasts" role={toast?.error ? 'alert' : 'status'}>
      {toast && (
        <div
          key={toast.id}
          className="toast"
          onPointerEnter={() => setHeld(true)}
          onPointerLeave={() => setHeld(false)}
          onFocus={() => setHeld(true)}
          onBlur={() => setHeld(false)}
        >
          <span>{toast.text}</span>
          {toast.action && (
            <button type="button" onClick={toast.action.run}>
              {toast.action.label}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
