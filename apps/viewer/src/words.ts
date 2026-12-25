// The words people see for what the server stores: groups, names, steps.
// The Mac and Windows apps use the same ones (docs/UI-DESIGN.md).

import type { Author, Item, ProgressEntry, Question, Relation, Status } from './api'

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
export function describeStep(p: ProgressEntry): { what: string; note?: string } {
  switch (p.step) {
    case 'created':
      return { what: 'Created this to-do', note: p.note }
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
