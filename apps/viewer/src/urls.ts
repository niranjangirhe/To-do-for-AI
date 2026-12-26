// Addresses. A to-do always has its own (/items/td_x). The rest of the
// address says which list is around it, so Back, reload and new tabs keep it:
//
//   /?view=blocked&project=pr_x&kind=handoff&session=id
//   /?q=words&match=all&phrase=1&notdone=1&project=pr_x   a search
//   /items/td_x?view=blocked      beside that list (a page when narrow)
//   /items/td_x?full=1            as a page on any screen
//
// The `view` values are the ones the first viewer used, so old links work.

import { useCallback, useMemo } from 'react'
import { useLocation, useSearch } from 'wouter'
import type { Match } from './api'
import type { Group } from './words'

export type View = 'overview' | 'blocked' | 'active' | 'ready' | 'done' | 'all' | 'activity'

export const views: Record<View, { label: string; group?: Group }> = {
  overview: { label: 'Overview' },
  blocked: { label: 'Needs you', group: 'needs' },
  active: { label: 'Running', group: 'running' },
  ready: { label: 'Ready to start', group: 'ready' },
  done: { label: 'Done', group: 'done' },
  all: { label: 'All to-dos' },
  activity: { label: 'Activity' },
}

/** The ones along the top. */
export const mainViews: View[] = ['overview', 'blocked', 'active', 'ready', 'done']

/** `project` value for "No project". Only a search on the server knows it. */
export const NO_PROJECT = 'none'

export interface Filters {
  view: View
  project?: string
  kind?: 'todo' | 'handoff'
  session?: string
  /**
   * What is searched for; '' when the search field is empty. A search looks
   * through every to-do, whatever the view, and `project` is then its badge.
   */
  q?: string
  /** The badge that is on; missing for the best matches. */
  match?: Match
  /** Only the words next to each other, in the typed order. */
  phrase?: boolean
  notDone?: boolean
}

const matches: Match[] = ['best', 'context', 'all', 'id', 'linked', 'mentions']

/** The list without the search on top of it. */
export const withoutSearch = (f: Filters): Filters =>
  f.q === undefined ? f : { view: f.view, kind: f.kind, session: f.session }

/** The same search with nothing left out. */
export const widened = (f: Filters): Filters => ({ view: f.view, q: f.q, match: f.match })

export const isNarrowed = (f: Filters) => !!(f.phrase || f.notDone || f.project || f.kind || f.session)

export const placeLabel = (f: Filters) => (f.q === undefined ? views[f.view].label : 'Search')

export interface Place extends Filters {
  /** The open to-do. */
  item?: string
  full: boolean
  known: boolean
}

export function parse(path: string, search: string): Place {
  const p = new URLSearchParams(search)
  const v = p.get('view') ?? ''
  const kind = p.get('kind')
  const match = p.get('match') as Match
  const q = p.get('q')?.trim()
  const m = /^\/items\/([^/]+)\/?$/.exec(path)
  return {
    view: Object.hasOwn(views, v) ? (v as View) : 'overview', // also the old "open"
    project: p.get('project') || undefined,
    kind: kind === 'handoff' || kind === 'todo' ? kind : undefined,
    session: p.get('session') || undefined,
    q,
    match: q !== undefined && matches.includes(match) ? match : undefined,
    phrase: (q !== undefined && p.get('phrase') === '1') || undefined,
    notDone: (q !== undefined && p.get('notdone') === '1') || undefined,
    item: m ? m[1] : undefined,
    full: p.get('full') === '1',
    known: !!m || path === '/' || path === '',
  }
}

function query(f: Filters, full = false): string {
  const p = new URLSearchParams()
  if (f.view !== 'overview') p.set('view', f.view)
  for (const k of ['project', 'kind', 'session'] as const) {
    const v = f[k]
    if (v) p.set(k, v)
  }
  if (f.q !== undefined) {
    p.set('q', f.q)
    if (f.match) p.set('match', f.match)
    if (f.phrase) p.set('phrase', '1')
    if (f.notDone) p.set('notdone', '1')
  }
  if (full) p.set('full', '1')
  const s = p.toString()
  return s ? '?' + s : ''
}

export const listUrl = (f: Filters) => '/' + query(f)
export const itemUrl = (id: string, f: Filters = { view: 'overview' }, full = false) =>
  `/items/${encodeURIComponent(id)}` + query(f, full)

/** Set on entries opened from the list, so "back" can really go back. */
export const fromList = { fromList: true }

export function usePlace() {
  const [path, navigate] = useLocation()
  const search = useSearch()
  const place = useMemo(() => parse(path, search), [path, search])
  const list = listUrl(place)
  /** Leaves the open to-do for the list it came from. */
  const leave = useCallback(() => {
    if ((history.state as { fromList?: boolean } | null)?.fromList) history.back()
    else navigate(list)
  }, [list, navigate])
  return { place, navigate, leave, list }
}
