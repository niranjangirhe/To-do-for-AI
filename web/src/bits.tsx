import type { ReactNode } from 'react'
import type { Author, Kind, Priority, Status } from './api'
import { statusLabel } from './format'

export function StatusChip({ status }: { status: Status }) {
  return <span className={`chip status-${status}`}>{statusLabel[status]}</span>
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

export function AuthorName({ author }: { author: Author }) {
  return (
    <span className={`author author-${author.type}`} title={author.type === 'agent' ? 'Agent' : 'Person'}>
      {author.type === 'agent' ? '◆ ' : ''}
      {author.name}
    </span>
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
        For your security, this page only works after it's opened from the app, or with{' '}
        <code>todo open</code> in a terminal. That signs this browser in.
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
