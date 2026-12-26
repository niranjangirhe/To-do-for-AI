// The words people see for what the server stores: groups, names, steps.
// The Mac and Windows apps use the same ones (docs/UI-DESIGN.md).

import type { Author, ContextVersionInfo, Item, Kind, Match, ProgressEntry, Question, Relation, SearchInfo, Status } from './api'

export type Group = 'needs' | 'running' | 'ready' | 'done'

export const groupOfStatus = (s: Status): Group =>
  s === 'blocked' ? 'needs' : s === 'open' ? 'ready' : s === 'done' || s === 'cancelled' ? 'done' : 'running'

/** How many questions wait for you, from a list row or an open to-do. */
export const openQuestionCount = (it: { open_questions?: number; questions?: Question[] }) =>
  it.questions ? it.questions.filter((q) => q.status === 'open').length : (it.open_questions ?? 0)

/**
 * A to-do with an open question needs you, whatever its status: the agent
 * may go on with the rest meanwhile. So does a blocked one without any.
 */
export function groupOf(it: { status: Status; open_questions?: number; questions?: Question[] }): Group {
  const g = groupOfStatus(it.status)
  return g !== 'done' && openQuestionCount(it) > 0 ? 'needs' : g
}

export const groupLabel: Record<Group, string> = {
  needs: 'Needs you',
  running: 'Running',
  ready: 'Ready to start',
  done: 'Done',
}

export const statusLabel = (s: Status) => (s === 'cancelled' ? 'Cancelled' : groupLabel[groupOfStatus(s)])

/** The same for an item: "Needs you" while it has an open question. */
export const itemStatusLabel = (it: Parameters<typeof groupOf>[0]) =>
  it.status === 'cancelled' ? 'Cancelled' : groupLabel[groupOf(it)]

export const isClosed = (s: Status) => groupOfStatus(s) === 'done'

export const promptFor = (id: string) => `Start the to-do ${id}`

/** For a first to-do, in any agent and folder: it works in an empty chat. */
export const firstPrompt =
  'Add a to-do to my To-do for AI list: plan a weekend trip. Include a short summary and three things to decide.'

/** "Claude Code, Codex or Antigravity" */
const anyOf = (names: string[]) =>
  names.length < 2 ? (names[0] ?? '') : names.slice(0, -1).join(', ') + ' or ' + names.at(-1)

/** Above firstPrompt; without agents, why it isn't there. Undefined: not known. */
export function tryItOut(agents?: string[]): string {
  if (agents && !agents.length)
    return 'Connect an agent such as Claude Code or Codex. Then it can save to-dos here for you.'
  const where = agents ? anyOf(agents) : 'an agent such as Claude Code or Codex'
  return `Paste this prompt into a new chat in ${where}. Your first to-do then appears here by itself.`
}
export const tryItOutHint = 'If the agent was open before you connected it, restart it first.'

/** What the server needs as the final note when a person ticks an item off. */
export const DONE_NOTE = 'Marked as done by the user.'

const friendly: Record<string, string> = {
  'claude-code': 'Claude Code',
  claude: 'Claude',
  'claude-desktop': 'Claude',
  codex: 'Codex',
  antigravity: 'Antigravity',
  'antigravity-ide': 'Antigravity IDE',
  cursor: 'Cursor',
  'gemini-cli': 'Gemini CLI',
  opencode: 'OpenCode',
  windsurf: 'Windsurf',
  vscode: 'VS Code',
}

export const friendlyName = (name: string) => friendly[name.toLowerCase()] ?? name

export const authorName = (a: Author, me: string) =>
  a.type === 'human' && a.name === me ? 'You' : friendlyName(a.name)

/** "by Claude Code", "by you" */
export const by = (a: Author, me: string) => 'by ' + authorName(a, me).replace(/^You$/, 'you')

/** The chat something was done in, if it's known. */
export const chatOf = (a: Author) => a.session_name?.trim() && `Chat: ${a.session_name.trim()}`

export const isMe = (name: string, me: string) => name.trim().toLowerCase() === me.toLowerCase()

// Steps the server writes on its own (mirrors core.AutomaticSteps). They say
// nothing about the work itself.
const automatic = new Set(['created', 'pulled', 'picked up', 'status', 'converted', 'done', 'synced'])

const newest = (it: Item, test: (p: ProgressEntry) => boolean) => it.progress?.findLast(test)

/** The last thing someone reported, leaving out the automatic steps. */
export const lastStep = (it: Item) => newest(it, (p) => !automatic.has(p.step))

const isAnswer = (p: ProgressEntry) => p.step === 'answer' && p.author.type === 'human'

export const openQuestions = (it: Item) => (it.questions ?? []).filter((q) => q.status === 'open')

/** What a row says about the questions that wait: the first one, and how many. */
export function questionsLine(qs: Question[]): string {
  const first = qs[0].question
  return qs.length > 1 ? `${qs.length} questions: ${first}` : first
}

/** Who answered, for under an answer: "You answered", "Codex answered for you". */
export function answeredBy(q: Question, me: string): string {
  if (!q.answered_by) return 'Answered'
  const who = authorName(q.answered_by, me)
  return q.on_behalf ? `${who} answered for you` : `${who} answered`
}

export const relationLabel: Record<Relation, string> = {
  parent: 'Parent',
  child: 'Child',
  sibling: 'Sibling',
  after: 'Comes after',
  before: 'Comes before',
  related: 'Related',
}

/**
 * What the agent is asking on a blocked item that has no question of its
 * own (asked before 0.6, or by an agent that only set the status), and who.
 */
export function questionOf(it: Item): { who: string; text?: string } {
  const p = newest(it, (e) => !automatic.has(e.step) && e.author.type === 'agent')
  if (p) return { who: friendlyName(p.author.name), text: p.note || sentence(p.step) }
  const by = newest(it, (e) => e.author.type === 'agent')?.author ?? it.updated_by
  return { who: by.type === 'agent' ? friendlyName(by.name) : 'An agent' }
}

/** Answered with nothing else asked, and no agent has reported anything since. */
export const isAnswered = (it: Item) => {
  const p = lastStep(it)
  return groupOf(it) === 'ready' && !!p && isAnswer(p)
}

/** The status in the open to-do: "Answered" until an agent picks it up. */
export const statusWords = (it: Item) =>
  isAnswered(it) ? 'Answered' : itemStatusLabel(it)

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
export function describeStep(p: ProgressEntry, kind: Kind = 'todo'): { what: string; note?: string } {
  switch (p.step) {
    case 'created':
      return { what: kind === 'handoff' ? 'Created this handoff' : 'Created this to-do' }
    case 'pulled':
      return { what: 'Started' } // its note only repeats the status
    case 'synced':
      return { what: 'Synced', note: p.note }
    case 'picked up':
      return { what: 'Picked up' }
    case 'done':
      return { what: 'Marked as done', note: p.note === DONE_NOTE ? undefined : p.note }
    case 'answer':
      return { what: 'Answered', note: p.note }
    case 'question':
      return { what: 'Asked a question', note: p.note }
    case 'question withdrawn':
      return { what: 'Withdrew a question', note: p.note }
    case 'status':
      return { what: statusSentence(p.note ?? '') }
    case 'converted':
      return { what: p.note?.endsWith('handoff') ? 'Turned into a handoff' : 'Turned into a to-do' }
    default:
      return { what: sentence(p.step), note: p.note }
  }
}

function statusSentence(change: string): string {
  switch (change.split(' → ')[1]) {
    case 'open':
      return 'Moved to ready to start'
    case 'done':
      return 'Marked as done'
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

export const count = (n: number) => (n === 1 ? '1 to-do' : `${n} to-dos`)

// ---------- one to-do's progress ----------

/** One line of it: a step, or a change to the context. */
export interface TimelineEntry extends ProgressEntry {
  /** Stays the same when newer ones come, so an opened one stays open. */
  key: string
  isContext: boolean
}

/**
 * Everything recorded about a to-do, newest first. A context that came with
 * the to-do is part of creating it.
 */
export function timeline(it: Item, versions: ContextVersionInfo[]): TimelineEntry[] {
  const changes = versions
    .filter((v) => v.version > 1 || v.created_at !== it.created_at)
    .sort((a, b) => a.version - b.version)
    .map((v) => ({ at: v.created_at, author: v.author, step: '', isContext: true }))
  const steps = (it.progress ?? []).map((p) => ({ ...p, isContext: false }))
  const seen = new Map<string, number>()
  // Oldest first; the sort keeps the order of equal ones.
  return [...changes, ...steps]
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at))
    .map((e) => {
      const key = `${e.at}|${e.isContext}|${e.step}`
      const n = (seen.get(key) ?? 0) + 1
      seen.set(key, n)
      return { ...e, key: `${key}|${n}` }
    })
    .reverse()
}

export const contextChanged = 'Changed the context'

/** Progress shows this many entries until asked for more. */
export const PROGRESS_SHOWN = 10

/** Too long to show in full unasked: it is cut to five lines. */
export const isLong = (s: string) => [...s].length > 400 || s.split('\n').length > 7

// ---------- search ----------

export const matchLabel: Record<Match, string> = {
  best: 'Best matches',
  context: 'Context',
  all: 'All',
  id: 'This to-do',
  linked: 'Linked',
  mentions: 'Mentions',
}

export const matchHelp: Record<Match, string> = {
  best: 'Every word is in the title, summary or notes',
  context: 'Some of the words are only in the context',
  all: 'Best matches first, then those found in the context',
  id: 'The to-do with this ID',
  linked: 'To-dos linked to it',
  mentions: 'To-dos with this ID in their text',
}

/**
 * The ID a search asks for, also inside a pasted start prompt or link, or
 * while it is being typed (mirrors idIn in internal/core/find.go).
 */
export function idIn(q: string): string | undefined {
  const s = q.trim().toLowerCase()
  return /^td_[a-z0-9]*$/.test(s) ? s : /\btd_[0-9a-hjkmnp-tv-z]{6}\b/.exec(s)?.[0]
}

/** The badges to choose from: those with to-dos, and the chosen one. */
export function offered(info: SearchInfo): Match[] {
  const all: Match[] = info.id ? ['id', 'linked', 'mentions'] : ['best', 'context', 'all']
  return all.filter((m) => m === info.match || (info.counts[m] ?? 0) > 0)
}

/** Below the results: what else there is, and the badge that shows it. */
export function moreFound(info: SearchInfo): { text: string; match: Match } | undefined {
  if (!info.id) {
    const n = info.counts.context ?? 0
    return info.match === 'best' && n > 0 ? { text: `${n} more in the context`, match: 'context' } : undefined
  }
  const n = info.counts.mentions ?? 0
  if (info.match !== 'id' || !n) return
  const other = info.counts.id ? 'other ' : ''
  return { text: `Mentioned in ${n} ${other}${n === 1 ? 'to-do' : 'to-dos'}`, match: 'mentions' }
}

export function nothingFound(q: string, info: SearchInfo | undefined, narrowed: boolean): string {
  if (info?.id)
    return info.match === 'linked'
      ? 'No to-do is linked to it.'
      : info.match === 'mentions'
        ? 'No to-do mentions this ID.'
        : 'No to-do has this ID.'
  return `Nothing found for “${q}”${narrowed ? ' with these filters.' : '.'}`
}
