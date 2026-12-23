// The words people see for what the server stores: groups, names, steps.
// The Mac and Windows apps use the same ones (docs/UI-DESIGN.md).

import type { Author, Item, ProgressEntry, Status } from './api'

export type Group = 'needs' | 'running' | 'ready' | 'done'

export const groupOf = (s: Status): Group =>
  s === 'blocked' ? 'needs' : s === 'open' ? 'ready' : s === 'done' || s === 'cancelled' ? 'done' : 'running'

export const groupLabel: Record<Group, string> = {
  needs: 'Needs you',
  running: 'Running',
  ready: 'Ready to start',
  done: 'Done',
}

export const statusLabel = (s: Status) => (s === 'cancelled' ? 'Cancelled' : groupLabel[groupOf(s)])

export const isClosed = (s: Status) => groupOf(s) === 'done'

export const promptFor = (id: string) => `Start the to-do ${id}`

/** What the server needs as the final note when a person ticks an item off. */
export const DONE_NOTE = 'Marked as done by the user.'

const friendly: Record<string, string> = {
  'claude-code': 'Claude Code',
  claude: 'Claude',
  'claude-desktop': 'Claude',
  codex: 'Codex',
  antigravity: 'Antigravity',
  'antigravity-ide': 'Antigravity',
  cursor: 'Cursor',
  'gemini-cli': 'Gemini CLI',
  opencode: 'OpenCode',
  windsurf: 'Windsurf',
  vscode: 'VS Code',
}

export const friendlyName = (name: string) => friendly[name.toLowerCase()] ?? name

export const authorName = (a: Author, me: string) =>
  a.type === 'human' && a.name === me ? 'You' : friendlyName(a.name)

export const isMe = (name: string, me: string) => name.trim().toLowerCase() === me.toLowerCase()

// Steps the server writes on its own (mirrors core.AutomaticSteps). They say
// nothing about the work itself.
const automatic = new Set(['created', 'pulled', 'picked up', 'status', 'converted', 'done'])

const newest = (it: Item, test: (p: ProgressEntry) => boolean) => it.progress?.findLast(test)

/** The last thing someone reported, leaving out the automatic steps. */
export const lastStep = (it: Item) => newest(it, (p) => !automatic.has(p.step))

const isAnswer = (p: ProgressEntry) => p.step === 'answer' && p.author.type === 'human'

/** What the agent is asking on an item that needs you, and who asks. */
export function questionOf(it: Item): { who: string; text?: string } {
  const p = newest(it, (e) => !automatic.has(e.step) && e.author.type === 'agent')
  if (p) return { who: friendlyName(p.author.name), text: p.note || sentence(p.step) }
  const by = newest(it, (e) => e.author.type === 'agent')?.author ?? it.updated_by
  return { who: by.type === 'agent' ? friendlyName(by.name) : 'An agent' }
}

/** Answered, and no agent has reported anything since. */
export const isAnswered = (it: Item) => {
  const p = lastStep(it)
  return it.status === 'open' && !!p && isAnswer(p)
}

/** The status in the open to-do: "Answered" until an agent picks it up. */
export const statusWords = (it: Item) => (isAnswered(it) ? 'Answered' : statusLabel(it.status))

/** Who has it: the person it's for, or the agent working on it. */
export function whoHas(it: Item, me: string): string {
  if (it.for) return isMe(it.for, me) ? 'Me' : friendlyName(it.for)
  if (it.status !== 'open' || isAnswered(it)) {
    const p = newest(it, (e) => e.author.type === 'agent')
    if (p) return friendlyName(p.author.name)
    if (isClosed(it.status)) return authorName(it.updated_by, me)
  }
  return 'Any agent'
}

const sentence = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : s)

/** One timeline entry in plain words. */
export function describeStep(p: ProgressEntry): { what: string; note?: string } {
  switch (p.step) {
    case 'created':
      return { what: 'Created this to-do', note: p.note }
    case 'pulled':
      return { what: 'Started' } // its note only repeats the status
    case 'picked up':
      return { what: 'Picked up' }
    case 'done':
      return { what: 'Marked as done', note: p.note === DONE_NOTE ? undefined : p.note }
    case 'answer':
      return { what: 'Answered', note: p.note }
    case 'status':
      return { what: statusSentence(p.note ?? '') }
    case 'converted':
      return { what: p.note?.endsWith('handoff') ? 'Turned into a handoff' : 'Turned into a to-do' }
    default:
      return { what: sentence(p.step), note: p.note }
  }
}

function statusSentence(change: string): string {
  const [from, to] = change.split(' → ')
  switch (to) {
    case 'open':
      return from === 'done' || from === 'cancelled' ? 'Moved back to the list' : 'Moved to ready to start'
    case 'in_progress':
      return 'Started'
    case 'picked_up':
      return 'Picked up'
    case 'blocked':
      return 'Asked for you'
    case 'cancelled':
      return 'Cancelled'
    default:
      return 'Changed the status'
  }
}
