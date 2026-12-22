import DOMPurify from 'dompurify'
import { Marked } from 'marked'

const escapeHtml = (s: string) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

// Notes are written by agents and can contain anything copied from the web.
// Raw HTML in the Markdown is shown as text, never rendered, and the output
// is sanitized as a second layer.
const md = new Marked({
  gfm: true,
  renderer: {
    html: ({ text }) => escapeHtml(text),
    // The page never loads anything from elsewhere: a picture becomes a link.
    image: ({ href, text }) => `<a href="${escapeHtml(href)}">${escapeHtml(text || href)}</a>`,
    // They sit under the page's own third-level headings.
    heading({ tokens, depth }) {
      const h = `h${Math.min(6, depth + 3)}`
      return `<${h}>${this.parser.parseInline(tokens)}</${h}>\n`
    },
    checkbox: ({ checked }) => (checked ? '☑ ' : '☐ '),
  },
})

DOMPurify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName !== 'A') return
  // Only web addresses. A relative link would point into this app.
  if (!/^https?:\/\//i.test(node.getAttribute('href') ?? '')) {
    node.removeAttribute('href')
    return
  }
  node.setAttribute('target', '_blank')
  node.setAttribute('rel', 'noopener noreferrer')
})

export function renderMarkdown(src: string): string {
  const html = md.parse(src, { async: false })
  return DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true },
    FORBID_TAGS: ['style', 'form', 'input', 'button', 'textarea', 'select', 'img', 'video', 'audio', 'dialog'],
    FORBID_ATTR: ['style', 'class', 'id', 'name'],
  })
}

const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString()

/**
 * "5 min ago", "Yesterday", "3 days ago", then a date. With `clock`, times
 * earlier the same day are clock times (10:58), as in a timeline.
 */
export function ago(iso: string, clock = false, now = new Date()): string {
  const at = new Date(iso)
  const s = Math.max(0, (now.getTime() - at.getTime()) / 1000)
  if (s < 45) return 'Just now'
  if (s < 59.5 * 60) return `${Math.max(1, Math.round(s / 60))} min ago`
  if (sameDay(at, now)) return clock ? clockTime(at) : `${Math.round(s / 3600)} h ago`
  const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()
  const days = Math.round((midnight(now) - midnight(at)) / 86_400_000)
  if (days <= 1) return 'Yesterday'
  if (days < 30) return `${days} days ago`
  return at.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

export const clockTime = (d: Date) => d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })

export const fullTime = (iso: string) =>
  new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })

/** The length as the server counts it: characters, not UTF-16 units. */
export const chars = (s: string) => [...s].length
