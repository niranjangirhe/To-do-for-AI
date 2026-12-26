// Types and calls for the REST API (/api/v1). Mirrors internal/core/types.go.

export type Kind = 'todo' | 'handoff'
export type Status = 'open' | 'in_progress' | 'blocked' | 'picked_up' | 'done' | 'cancelled'
export type Priority = 'low' | 'normal' | 'high'

export interface Author {
  type: 'human' | 'agent'
  name: string
  model?: string
  /** Which chat of the agent: its session/thread ID and title at write time. */
  session_id?: string
  session_name?: string
}

export interface Project {
  id: string
  name: string
  git_remote?: string
  created_at: string
}

export interface ItemSummary {
  id: string
  kind: Kind
  title: string
  summary?: string
  project?: string
  status: Status
  priority: Priority
  updated_at: string
  /** Progress steps about the work itself (automatic ones left out). */
  steps?: number
  /** Questions waiting for the user. With one, the item needs you. */
  open_questions?: number
}

/** Which of the to-dos a search found: the first three for words, the others for an ID. */
export type Match = 'best' | 'context' | 'all' | 'id' | 'linked' | 'mentions'

/** What the server says about a search, beside the to-dos (core.SearchInfo). */
export interface SearchInfo {
  /** The ID that was searched for; missing for words. */
  id?: string
  /** What the list holds, which can differ from what was asked for. */
  match: Match
  counts: Partial<Record<Match, number>>
}

export interface ProgressEntry {
  at: string
  author: Author
  step: string
  note?: string
}

/** Something an agent asks the user about one item. */
export interface Question {
  id: string
  item_id: string
  question: string
  /** closed: withdrawn, or the item was finished first. */
  status: 'open' | 'answered' | 'closed'
  asked_by: Author
  asked_at: string
  answer?: string
  answered_by?: Author
  answered_at?: string
  closed_at?: string
  /** An agent gave the answer because the user told it to. */
  on_behalf?: boolean
}

export type Relation = 'parent' | 'child' | 'sibling' | 'after' | 'before' | 'related'

/** A linked item, as seen from the item it is listed on. */
export interface LinkedItem {
  relation: Relation
  id: string
  title: string
  kind: Kind
  status: Status
  open_questions?: number
  /** Who linked them. Missing for siblings: nobody links those. */
  created_by?: Author
  created_at?: string
}

export interface Item {
  id: string
  kind: Kind
  title: string
  notes?: string
  summary?: string
  status: Status
  priority: Priority
  project?: Project
  tags?: string[]
  for?: string
  created_by: Author
  updated_by: Author
  created_at: string
  updated_at: string
  completed_at?: string
  context_version: number
  context?: string
  progress?: ProgressEntry[]
  questions?: Question[]
  links?: LinkedItem[]
}

export interface ListResult {
  items: ItemSummary[]
  next_cursor?: string
  project?: Project
  /** Only for a search with `match`. */
  search?: SearchInfo
}

export interface ActivityEntry {
  at: string
  author: Author
  item_id: string
  item_title: string
  item_kind: Kind
  type: 'progress' | 'context'
  step?: string
  note?: string
  version?: number
}

export interface ContextVersionInfo {
  version: number
  author: Author
  created_at: string
  chars: number
}

export interface ChangeEvent {
  type:
    | 'item.created'
    | 'item.updated'
    | 'item.deleted'
    | 'project.created'
    | 'question.asked'
    | 'question.answered'
    | 'question.closed'
    | 'list.changed'
    | 'sync.changed'
  item_id?: string
  question_id?: string
  author: Author
  at: string
}

/** How the online list and its copy on this computer are synced. */
export interface SyncState {
  /** False for a list that is only on this computer. */
  on: boolean
  state: 'synced' | 'syncing' | 'offline' | 'first' | 'update' | 'problem' | 'direct'
  waiting: number
  line?: string
  problem?: string
  synced_at?: string
  needs_you: SyncChange[]
}

/** Changes that couldn't be made in the online list. */
export interface SyncChange {
  id: string
  reason: string
  item_id?: string
  title?: string
  message: string
  changes: { what: string; text?: string; author: Author; at: string }[]
  can_restore: boolean
  can_try_again: boolean
}

/** The browser isn't signed in (no session cookie, or it expired). */
export class SignedOutError extends Error {}

/** No answer: the server is stopped, or the network is down. */
export class OfflineError extends Error {}

/** The server said no. `field` names the input at fault, if there is one. */
export class ApiError extends Error {
  status: number
  field?: string
  constructor(status: number, message: string, field?: string) {
    super(message)
    this.status = status
    this.field = field
  }
}

/** Can't be reached, or its database can't: worth trying again soon. */
export const isDown = (e?: Error): boolean => e instanceof OfflineError || (e instanceof ApiError && e.status >= 502)

/** What to tell a person about a failed change. */
export function errorText(e: unknown): string {
  if (e instanceof SignedOutError) return 'You’re signed out, so this wasn’t saved.'
  if (e instanceof OfflineError) return 'Can’t reach the list, so this wasn’t saved.'
  const m = e instanceof Error ? e.message : ''
  return m ? m[0].toUpperCase() + m.slice(1) + (/[.!?]$/.test(m) ? '' : '.') : 'Something went wrong.'
}

const TIMEOUT = 30_000

export async function api<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  const abort = new AbortController()
  const timer = window.setTimeout(() => abort.abort(), TIMEOUT)
  try {
    const res = await fetch('/api/v1' + path, {
      method,
      signal: abort.signal,
      credentials: 'same-origin',
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    if (res.status === 401) throw new SignedOutError('signed out')
    if (!res.ok) {
      const err = await res.json().then(
        (b) => b?.error,
        () => undefined, // not JSON
      )
      throw new ApiError(res.status, err?.message ?? res.statusText, err?.field)
    }
    if (res.status === 204) return undefined as T
    return (await res.json()) as T
  } catch (e) {
    if (e instanceof SignedOutError || e instanceof ApiError) throw e
    throw new OfflineError('no answer from the server')
  } finally {
    window.clearTimeout(timer)
  }
}

export interface ListFilter {
  project_id?: string
  kind?: Kind
  status?: Status[]
  include_done?: boolean
  q?: string
  /** Chat ID, or part of a chat name: items that chat created or changed. */
  session?: string
  /** Which of the found ones to list. The answer then has `search`. */
  match?: Match
  /** Only the words of `q` next to each other, in that order. */
  phrase?: boolean
  limit?: number
  cursor?: string
}

/** Every item that matches, however many pages that takes. */
export async function listAllItems(f: ListFilter, onPart?: (items: ItemSummary[]) => void): Promise<ItemSummary[]> {
  return (await listAll(f, onPart)).items
}

/** The same for a search, best match first, with what else it found. */
export const searchItems = (f: ListFilter & { q: string; match: Match }) => listAll(f)

async function listAll(f: ListFilter, onPart?: (items: ItemSummary[]) => void) {
  let search: SearchInfo | undefined
  const seen = new Map<string, ItemSummary>() // pages shift when something changes in between
  let cursor: string | undefined
  do {
    const page = await listItems({ ...f, limit: 100, cursor })
    for (const it of page.items) if (!seen.has(it.id)) seen.set(it.id, it)
    search ??= page.search
    cursor = page.next_cursor
    if (cursor) onPart?.([...seen.values()])
  } while (cursor)
  return { items: [...seen.values()], search }
}

export function listItems(f: ListFilter): Promise<ListResult> {
  const p = new URLSearchParams()
  if (f.project_id) p.set('project_id', f.project_id)
  if (f.kind) p.set('kind', f.kind)
  if (f.status?.length) p.set('status', f.status.join(','))
  if (f.include_done) p.set('include_done', 'true')
  if (f.q) p.set('q', f.q)
  if (f.session) p.set('session', f.session)
  if (f.match) p.set('match', f.match)
  if (f.phrase) p.set('phrase', 'true')
  if (f.limit) p.set('limit', String(f.limit))
  if (f.cursor) p.set('cursor', f.cursor)
  return api<ListResult>('/items?' + p.toString())
}

const itemPath = (id: string) => `/items/${encodeURIComponent(id)}`

export const getItem = (id: string) => api<Item>(itemPath(id))

/** Without the context, which can be long. For rows in a list. */
export const getItemProgress = (id: string) => api<Item>(itemPath(id) + '?include=progress')

export interface NewItem {
  title: string
  for?: string
  summary?: string
  priority?: Priority
  project_id?: string
}
export const createItem = (body: NewItem) => api<{ item: Item }>('/items', 'POST', body).then((r) => r.item)

export interface ItemPatch {
  title?: string
  summary?: string
  notes?: string
  priority?: Priority
  status?: Status
  tags?: string[]
  for?: string
  /** '' takes it out of its project. */
  project_id?: string
}
export const patchItem = (id: string, body: ItemPatch) => api<Item>(itemPath(id), 'PATCH', body)
export const deleteItem = (id: string) => api<void>(itemPath(id), 'DELETE')
export const completeItem = (id: string, note: string) => api<Item>(itemPath(id) + '/complete', 'POST', { note })
export const addProgress = (id: string, step: string, note: string) =>
  api<Item>(itemPath(id) + '/progress', 'POST', { step, note })
export const answerQuestion = (questionId: string, answer: string) =>
  api<Question>(`/questions/${encodeURIComponent(questionId)}/answer`, 'POST', { answer })
export const replaceContext = (id: string, context: string) =>
  api<Item>(itemPath(id) + '/context', 'PUT', { context, mode: 'replace' })

const changePath = (id: string, act: string) => `/sync/changes/${encodeURIComponent(id)}/${act}`
export const getSync = () => api<SyncState>('/sync')
export const syncNow = () => api<SyncState>('/sync', 'POST')
/** Gets the whole list anew. Refused while changes wait to be sent. */
export const downloadAgain = () => api<SyncState>('/sync/download', 'POST')
export const retryChange = (id: string) => api<SyncState>(changePath(id, 'retry'), 'POST')
export const discardChange = (id: string) => api<SyncState>(changePath(id, 'discard'), 'POST')
export const restoreChange = (id: string) => api<Item>(changePath(id, 'restore'), 'POST').then(getSync)

export const getMe = () => api<{ author: { name: string } }>('/me').then((r) => r.author.name)

/** Names of the agents connected on the server's computer; undefined if it can't know. */
export const getAgents = () => api<{ agents?: string[] }>('/agents').then((r) => r.agents)

export const listProjects = () => api<{ projects: Project[] }>('/projects').then((r) => r.projects)

export function getActivity(f: { project_id?: string; session?: string; before?: string; limit?: number }) {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(f)) if (v) p.set(k, String(v))
  return api<{ activity: ActivityEntry[] }>('/activity?' + p.toString()).then((r) => r.activity)
}

export const contextVersions = (id: string) =>
  api<{ versions: ContextVersionInfo[] }>(itemPath(id) + '/context/versions').then((r) => r.versions)

export const contextAt = (id: string, v: number) =>
  api<{ version: number; context: string }>(itemPath(id) + `/context/versions/${v}`).then((r) => r.context)
