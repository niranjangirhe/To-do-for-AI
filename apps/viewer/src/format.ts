import DOMPurify from 'dompurify'
import { Marked } from 'marked'
import type { Status } from './api'

const escapeHtml = (s: string) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

// Context is written by agents and can contain anything copied from the web.
// Raw HTML in the Markdown is shown as text, never rendered, and the output
// is sanitized as a second layer.
const md = new Marked({
  gfm: true,
  renderer: {
    html: ({ text }) => escapeHtml(text),
  },
})

DOMPurify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  }
})

export function renderMarkdown(src: string): string {
  const html = md.parse(src, { async: false })
  return DOMPurify.sanitize(html, { USE_PROFILES: { html: true }, FORBID_TAGS: ['style', 'form', 'input'] })
}

export function ago(iso: string, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000))
  if (s < 45) return 'just now'
  const m = Math.round(s / 60)
  if (m < 60) return `${m}m ago`
  const h = Math.round(m / 60)
  if (h < 24) return `${h}h ago`
  const d = Math.round(h / 24)
  if (d < 30) return `${d}d ago`
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

export const fullTime = (iso: string) =>
  new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })

export const statusLabel: Record<Status, string> = {
  open: 'Open',
  in_progress: 'In progress',
  blocked: 'Blocked',
  picked_up: 'Picked up',
  done: 'Done',
  cancelled: 'Cancelled',
}

// Steps the server writes on its own (mirrors core.AutomaticSteps). They
// don't count as work having been done.
const automaticSteps = new Set(['created', 'pulled', 'picked up', 'status', 'converted', 'done'])

export const workSteps = (progress: { step: string }[] = []) =>
  progress.filter((p) => !automaticSteps.has(p.step)).length

export type PlainProgress = 'not_started' | 'just_started' | 'in_progress' | 'blocked' | 'completed' | 'cancelled'

/** Progress in plain words, from the status and how many work steps exist. */
export function plainProgress(status: Status, steps = 0): PlainProgress {
  switch (status) {
    case 'open':
      return steps > 0 ? 'in_progress' : 'not_started'
    case 'in_progress':
    case 'picked_up':
      return steps > 0 ? 'in_progress' : 'just_started'
    case 'blocked':
      return 'blocked'
    case 'done':
      return 'completed'
    case 'cancelled':
      return 'cancelled'
  }
}

export const plainProgressLabel: Record<PlainProgress, string> = {
  not_started: 'Not started',
  just_started: 'Just started',
  in_progress: 'In progress',
  blocked: 'Blocked',
  completed: 'Completed',
  cancelled: 'Cancelled',
}
