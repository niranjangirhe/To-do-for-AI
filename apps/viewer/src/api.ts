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
}

export interface ProgressEntry {
  at: string
  author: Author
  step: string
  note?: string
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
}

export interface ListResult {
  items: ItemSummary[]
  next_cursor?: string
  project?: Project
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
  type: 'item.created' | 'item.updated' | 'item.deleted' | 'project.created'
  item_id?: string
  author: Author
  at: string
}

/** The browser isn't signed in (no session cookie, or it expired). */
export class SignedOutError extends Error {}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch('/api/v1' + path, {
    ...init,
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', ...init?.headers },
  })
  if (res.status === 401) throw new SignedOutError('signed out')
  if (!res.ok) {
    let message = res.statusText
    try {
      const body = await res.json()
      message = body?.error?.message ?? message
    } catch {
      // not JSON
    }
    throw new ApiError(res.status, message)
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}

export interface ListFilter {
  project_id?: string
  kind?: Kind
  status?: Status[]
  include_done?: boolean
  q?: string
  /** Chat ID, or part of a chat name: items that chat created or changed. */
  session?: string
  limit?: number
  cursor?: string
}

export function listItems(f: ListFilter): Promise<ListResult> {
  const p = new URLSearchParams()
  if (f.project_id) p.set('project_id', f.project_id)
  if (f.kind) p.set('kind', f.kind)
  if (f.status?.length) p.set('status', f.status.join(','))
  if (f.include_done) p.set('include_done', 'true')
  if (f.q) p.set('q', f.q)
  if (f.session) p.set('session', f.session)
  if (f.limit) p.set('limit', String(f.limit))
  if (f.cursor) p.set('cursor', f.cursor)
  return api<ListResult>('/items?' + p.toString())
}

export const getItem = (id: string) => api<Item>(`/items/${encodeURIComponent(id)}`)

export const listProjects = () =>
  api<{ projects: Project[] }>('/projects').then((r) => r.projects)

export const getActivity = (opts: { item_id?: string; limit?: number } = {}) => {
  const p = new URLSearchParams()
  if (opts.item_id) p.set('item_id', opts.item_id)
  p.set('limit', String(opts.limit ?? 30))
  return api<{ activity: ActivityEntry[] }>('/activity?' + p.toString()).then((r) => r.activity)
}

export const contextVersions = (id: string) =>
  api<{ versions: ContextVersionInfo[] }>(`/items/${encodeURIComponent(id)}/context/versions`).then(
    (r) => r.versions,
  )

export const contextAt = (id: string, v: number) =>
  api<{ version: number; context: string }>(
    `/items/${encodeURIComponent(id)}/context/versions/${v}`,
  ).then((r) => r.context)
