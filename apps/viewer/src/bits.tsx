import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Link } from 'wouter'
import type { Author, Kind, Priority, Status } from './api'
import { plainProgress, plainProgressLabel, statusLabel } from './format'

export function StatusChip({ status }: { status: Status }) {
  return <span className={`chip status-${status}`}>{statusLabel[status]}</span>
}

/** Progress in plain words ("Not started", "Just started", …) for the simple view. */
export function ProgressChip({ status, steps }: { status: Status; steps?: number }) {
  const p = plainProgress(status, steps)
  return <span className={`chip progress-${p}`}>{plainProgressLabel[p]}</span>
}

/** Text cut to a couple of lines, with "Read more" when it doesn't fit. */
export function ReadMore({ children, className = '' }: { children: ReactNode; className?: string }) {
  const ref = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [overflows, setOverflows] = useState(false)

  useLayoutEffect(() => {
    const el = ref.current
    if (!el || open) return
    const check = () => setOverflows(el.scrollHeight > el.clientHeight + 1)
    check()
    const ro = new ResizeObserver(check)
    ro.observe(el)
    return () => ro.disconnect()
  }, [open, children])

  return (
    <div className={`read-more ${className}`}>
      <div ref={ref} className={open ? '' : 'clamped'}>
        {children}
      </div>
      {(overflows || open) && (
        <button className="link" onClick={() => setOpen((o) => !o)} aria-expanded={open}>
          {open ? 'Show less' : 'Read more'}
        </button>
      )}
    </div>
  )
}

export function PriorityChip({ priority }: { priority: Priority }) {
  if (priority === 'normal') return null
  return <span className={`chip priority-${priority}`}>{priority === 'high' ? 'High' : 'Low'}</span>
}

export function KindMark({ kind }: { kind: Kind }) {
  return kind === 'handoff' ? (
    <span className="kind kind-handoff" title="Handoff">
      ⇄
    </span>
  ) : (
    <span className="kind kind-todo" title="To-do">
      ○
    </span>
  )
}

/** The author, with its chat name after it unless showChat is false. */
export function AuthorName({ author, showChat = true }: { author: Author; showChat?: boolean }) {
  const tip = [author.type === 'agent' ? 'Agent' : 'Person']
  if (author.session_name) tip.push(`Chat: ${author.session_name}`)
  if (author.session_id) {
    tip.push(`Chat ID: ${author.session_id}`)
    if (author.name === 'claude-code') tip.push(`Resume: claude --resume ${author.session_id}`)
  }
  return (
    <span className={`author author-${author.type}`} title={tip.join('\n')}>
      {author.type === 'agent' ? '◆ ' : ''}
      {author.name}
      {showChat && author.session_name && <span className="author-chat"> · {author.session_name}</span>}
    </span>
  )
}

/** Link to every item a chat created or changed, if the author names a chat. */
export function ChatLink({ author }: { author: Author }) {
  if (!author.session_id) return null
  return (
    <>
      {' '}
      ·{' '}
      <Link href={`/?view=all&session=${encodeURIComponent(author.session_id)}`} className="small">
        all from this chat
      </Link>
    </>
  )
}

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="empty">
      <h2>{title}</h2>
      {children}
    </div>
  )
}

export function SignedOut() {
  return (
    <div className="signed-out">
      <h1>Open the viewer from To-do for AI</h1>
      <p>
        For your security, this page only works after it's opened from the app, or with <code>todo open</code> in a
        terminal. That signs this browser in.
      </p>
    </div>
  )
}

/** Plain text with `inline code` shown as code. No other formatting, no HTML. */
export function Inline({ text }: { text: string }) {
  const parts = text.split(/(`[^`\n]+`)/)
  return (
    <>
      {parts.map((p, i) =>
        p.length > 2 && p.startsWith('`') && p.endsWith('`') ? <code key={i}>{p.slice(1, -1)}</code> : p,
      )}
    </>
  )
}
