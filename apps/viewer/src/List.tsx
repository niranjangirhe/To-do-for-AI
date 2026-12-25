import { useEffect, useRef, useState } from 'react'
import { Link } from 'wouter'
import {
  getActivity,
  getItemProgress,
  listAllItems,
  listItems,
  listProjects,
  type ActivityEntry,
  type Item,
  type ItemSummary,
  type ListFilter,
  type Project,
  type Status,
} from './api'
import { useActions } from './actions'
import { Inline, Loading, Menu, Notice, type MenuEntry } from './bits'
import { ago, fullTime } from './format'
import { Icon } from './icons'
import { useClock, useLive, useQuery } from './live'
import { SyncWords } from './Sync'
import { setTheme, themes, useTheme } from './theme'
import { focusWhenOpen } from './focus'
import { fromList, itemUrl, listUrl, mainViews, NO_PROJECT, usePlace, views, type Filters } from './urls'
import {
  authorName,
  describeStep,
  friendlyName,
  groupLabel,
  groupOf,
  lastStep,
  openQuestions,
  questionOf,
  questionsLine,
  type Group,
} from './words'

type Row = Omit<ItemSummary, 'status'> & { status: Status }

const groups: Group[] = ['needs', 'running', 'ready', 'done']

export const useProjects = () => useQuery('projects', listProjects).data

function serverFilter(f: Filters): ListFilter {
  return {
    project_id: f.project && f.project !== NO_PROJECT ? f.project : undefined,
    kind: f.kind,
    q: f.q,
    session: f.session,
  }
}

export function List() {
  const { place } = usePlace()
  return (
    <section className="list" aria-label={views[place.view].label}>
      <ListHead />
      {place.view === 'activity' ? <Activity /> : <Items />}
    </section>
  )
}

// ---------- the top: title, views, filters ----------

/**
 * On phones the views are one row that scrolls sideways, and the chosen one
 * can be past the edge. Brings it into view: when it changes, when the counts
 * arrive and make the row wider, and when the row is shown again.
 */
function useCurrentInView(view: string, counted: boolean) {
  const ref = useRef<HTMLElement>(null)
  useEffect(() => {
    const row = ref.current
    if (!row) return
    const reveal = () => {
      const tab = row.querySelector('[aria-current]')
      if (!tab || row.scrollWidth <= row.clientWidth) return
      const r = row.getBoundingClientRect()
      const t = tab.getBoundingClientRect()
      // A bit of the next view stays visible, so the row looks scrollable.
      const edge = 40
      if (t.left < r.left + edge) row.scrollLeft += t.left - r.left - edge
      else if (t.right > r.right - edge) row.scrollLeft += t.right - r.right + edge
    }
    // Also runs once at the start.
    const resized = new ResizeObserver(reveal)
    resized.observe(row)
    return () => resized.disconnect()
  }, [view, counted])
  return ref
}

function ListHead() {
  const { place, navigate } = usePlace()
  const { show, me } = useActions()
  const { live, problem } = useLive()
  const theme = useTheme()
  const projects = useProjects()
  const rows = useOpenRows(place)
  const tabs = useCurrentInView(place.view, !!rows.data)

  const go = (f: Partial<Filters>) => navigate(listUrl({ ...place, ...f }))
  const current = place.project === NO_PROJECT ? 'No project' : projects?.find((p) => p.id === place.project)?.name
  const projectEntries: MenuEntry[] = [
    { label: 'All projects', kind: 'radio', checked: !place.project, run: () => go({ project: undefined }) },
    ...(projects ?? []).map(
      (p: Project): MenuEntry => ({
        label: p.name,
        kind: 'radio',
        checked: place.project === p.id,
        run: () => go({ project: p.id }),
      }),
    ),
    {
      label: 'No project',
      kind: 'radio',
      checked: place.project === NO_PROJECT,
      run: () => go({ project: NO_PROJECT }),
    },
  ]
  const more: MenuEntry[] = [
    {
      label: 'Only handoffs',
      kind: 'check',
      checked: place.kind === 'handoff',
      run: () => go({ kind: place.kind === 'handoff' ? undefined : 'handoff' }),
    },
    {
      label: 'All to-dos, finished too',
      kind: 'check',
      checked: place.view === 'all',
      run: () => go({ view: place.view === 'all' ? 'overview' : 'all' }),
    },
    { label: 'Activity', run: () => go({ view: 'activity' }) },
  ]
  const footer = (
    <>
      <span className={live ? 'dot dot-live' : 'dot'} />
      {problem ? 'Not connected' : live ? 'Connected' : 'Connecting'}
      <SyncWords />
      <span className="menu-user clip">{me}</span>
    </>
  )

  return (
    <header className="list-head">
      <div className="title-row">
        <h1 tabIndex={-1}>{views[place.view].label}</h1>
        <div className="title-tools">
          <span className="wide-only">
            <Menu
              label={`Project: ${current ?? (place.project ? 'Project' : 'All projects')}`}
              className={place.project ? 'quiet on' : 'quiet'}
              entries={projectEntries}
            >
              <Icon name="folder" />
              <span className="clip">{current ?? (place.project ? 'Project' : 'All projects')}</span>
              <Icon name="down" size={15} />
            </Menu>
          </span>
          <span className="wide-only">
            <Menu
              label="More"
              className="quiet square"
              entries={[...more, { label: 'Keyboard shortcuts', run: () => show({ kind: 'keys' }) }]}
              footer={footer}
            >
              <Icon name="more" size={20} />
            </Menu>
          </span>
          <span className="phone-only">
            <Menu
              label="Projects and more"
              className="button square"
              entries={[
                { label: 'Projects', kind: 'heading' },
                ...projectEntries,
                { label: 'Show', kind: 'heading' },
                ...more,
                { label: 'Theme', kind: 'heading' },
                ...themes.map(
                  (t): MenuEntry => ({
                    label: t.label,
                    kind: 'radio',
                    checked: theme === t.key,
                    run: () => setTheme(t.key),
                  }),
                ),
              ]}
              footer={footer}
            >
              <Icon name="more" size={20} />
            </Menu>
          </span>
          <button
            type="button"
            className="button square phone-only"
            aria-label="Search or run a command"
            onClick={() => show({ kind: 'palette' })}
          >
            <Icon name="search" size={19} />
          </button>
        </div>
      </div>

      <nav aria-label="Views" className="views" ref={tabs}>
        {mainViews.map((v) => {
          const g = views[v].group
          const count = g && g !== 'done' ? rows.data?.filter((r) => groupOf(r) === g).length : undefined
          return (
            <Link key={v} href={listUrl({ ...place, view: v })} aria-current={place.view === v ? 'page' : undefined}>
              <span className="view-label" data-label={views[v].label}>
                {views[v].label}
              </span>
              {count !== undefined && <span className="count">{count}</span>}
            </Link>
          )
        })}
      </nav>

      <Chips
        chips={[
          place.project && { label: current ?? 'Project', without: { project: undefined }, phoneOnly: true },
          place.kind === 'handoff' && { label: 'Handoffs', without: { kind: undefined } },
          place.q && { label: `Matching “${place.q}”`, without: { q: undefined } },
          place.session && { label: 'From one chat', title: place.session, without: { session: undefined } },
        ]}
        filters={place}
      />
    </header>
  )
}

type Chip = { label: string; title?: string; without: Partial<Filters>; phoneOnly?: boolean }

function Chips({ chips, filters }: { chips: (Chip | false | '' | undefined)[]; filters: Filters }) {
  const on = chips.filter((c): c is Chip => !!c)
  if (!on.length) return null
  return (
    <ul className={on.every((c) => c.phoneOnly) ? 'chips phone-only' : 'chips'} aria-label="Filters">
      {on.map((c) => (
        <li key={c.label} className={c.phoneOnly ? 'phone-only' : ''}>
          <Link href={listUrl({ ...filters, ...c.without })} title={c.title} aria-label={`Remove filter: ${c.label}`}>
            <span className="clip">{c.label}</span>
            <Icon name="close" size={14} />
          </Link>
        </li>
      ))}
    </ul>
  )
}

// ---------- the to-dos ----------

/** Lays running changes and the "no project" filter over what the server sent. */
function useRows(items: ItemSummary[] | undefined, f: Filters): Row[] | undefined {
  const { statusOf } = useActions()
  return items?.flatMap((it): Row[] => {
    const status = statusOf(it)
    if (status === 'deleted' || (f.project === NO_PROJECT && it.project)) return []
    return [status === it.status ? it : { ...it, status }]
  })
}

/** Everything that isn't finished. Also gives the numbers in the view bar. */
function useOpenRows(f: Filters) {
  const sf = serverFilter(f)
  // Not shown in parts: what needs you may be on the last page.
  const res = useQuery<ItemSummary[]>('open' + JSON.stringify(sf), () => listAllItems(sf))
  return { ...res, data: useRows(res.data, f) }
}

function useClosedRows(f: Filters, wanted: boolean) {
  const sf: ListFilter = { ...serverFilter(f), status: ['done', 'cancelled'] }
  const res = useQuery<ItemSummary[]>(wanted ? 'closed' + JSON.stringify(sf) : null, (onPart) => listAllItems(sf, onPart))
  return { ...res, data: useRows(res.data, f) }
}

function Items() {
  useClock()
  const { place } = usePlace()
  const { problem } = useLive()
  const withClosed = place.view === 'done' || place.view === 'all'
  const open = useOpenRows(place)
  const closed = useClosedRows(place, withClosed)
  const byId = new Map([...(withClosed ? (closed.data ?? []) : []), ...(open.data ?? [])].map((r) => [r.id, r]))
  const rows = [...byId.values()].sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at))
  const details = useDetails(rows)

  const error = open.error ?? closed.error
  const loaded = open.data && (!withClosed || closed.data)
  if (!loaded) {
    if (problem || (error && !isBadFilter(error))) return <Down error={error} />
    if (error) return <Nothing />
    return (
      <Loading>
        <ul className="cards skeleton" aria-hidden="true">
          {[0, 1, 2, 3].map((i) => (
            <li key={i} className="card">
              <span className="check" />
              <div className="card-text">
                <span className="line" style={{ width: `${62 - i * 9}%` }} />
                <span className="line thin" style={{ width: `${88 - i * 7}%` }} />
              </div>
            </li>
          ))}
        </ul>
      </Loading>
    )
  }

  const only = views[place.view].group
  const shown = groups
    .filter((g) => (only ? g === only : g !== 'done' || place.view === 'all'))
    .map((g) => ({ g, rows: rows.filter((r) => groupOf(r) === g) }))
    .filter((s) => s.rows.length)
  if (!shown.length) return <Nothing />

  return (
    <>
      {shown.map(({ g, rows }) => (
        <section key={g} className="group">
          <h2>
            <span className={`tint-${g}`}>
              <Icon name={g} weight={2.2} />
            </span>
            {groupLabel[g]}
          </h2>
          <ul className="cards">
            {rows.map((r) => (
              <Card key={r.id} it={r} detail={details.get(r.id)} />
            ))}
          </ul>
        </section>
      ))}
    </>
  )
}

/** The server refused the filter itself, such as a project that's gone. */
const isBadFilter = (e: Error) => 'status' in e && (e.status as number) < 500

/** Nothing to show here: say why, and what to do about it. */
function Nothing() {
  const { place } = usePlace()
  const { show } = useActions()
  const filtered = !!(place.project || place.kind || place.q || place.session)
  const overview = place.view === 'overview' || place.view === 'all'
  // Is the list new, or is everything done?
  const done = useQuery(overview && !filtered ? 'any-done' : null, () => listItems({ status: ['done'], limit: 1 }))

  if (filtered)
    return (
      <Notice icon="search" title="Nothing matches">
        <p>
          {place.q ? `No to-dos here mention “${place.q}”.` : 'No to-dos here fit this filter.'}
          {place.q && place.view !== 'all' && (
            <>
              {' '}
              <Link href={listUrl({ ...place, view: 'all' })}>Look in finished ones too</Link>
            </>
          )}
        </p>
        <Link className="button" href={listUrl({ view: place.view })}>
          Show everything
        </Link>
      </Notice>
    )
  if (!overview) return <p className="nothing">Nothing here right now.</p>
  if (!done.data && !done.error) return null
  return (
    <Notice icon="list" title={done.data?.items.length ? 'All done' : 'No to-dos yet'}>
      <p>
        Add one yourself, or tell an agent:
        <br />
        “save this as a to-do for later.”
      </p>
      <button type="button" className="button primary" onClick={() => show({ kind: 'new' })}>
        New to-do
      </button>
    </Notice>
  )
}

/** Nothing was loaded before the connection went. */
export function Down({ error }: { error?: Error }) {
  const { problem, refresh } = useLive()
  if (problem === 'signed-out') return null // the banner says it
  const w = downWords(problem)
  return (
    <Notice down icon={w.icon} title={problem ? w.title : 'Can’t load your list'}>
      <p>{problem ? w.text : (error?.message ?? 'Something went wrong.')}</p>
      <button type="button" className="button primary" onClick={refresh}>
        Try again
      </button>
    </Notice>
  )
}

const onThisComputer = /^(localhost|127\.|\[::1\])/.test(location.hostname)

export function downWords(problem?: string) {
  return problem !== 'database' && onThisComputer
    ? {
        icon: 'offline' as const,
        title: 'The list is stopped',
        text: 'Agents can’t save or read to-dos until you start it again from the To-do for AI app. Nothing was lost.',
      }
    : {
        icon: 'info' as const,
        title: 'Can’t reach your list',
        text: 'Changes can’t be saved until it reconnects. It keeps trying by itself.',
      }
}

/**
 * List rows leave out the last step, the question and who it's for. Fetch the
 * items that show one of them, a few at a time, and again when they change.
 */
function useDetails(rows: Row[]) {
  const [, render] = useState(0)
  const wanted = rows.filter((r) => r.kind === 'handoff' || ['needs', 'running'].includes(groupOf(r)))
  const queue = useRef<Row[]>([])
  const busy = useRef(0)
  const alive = useRef(true)
  const key = wanted.map((r) => r.id + r.updated_at).join()

  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
    }
  }, [])
  useEffect(() => {
    queue.current = wanted.filter((r) => details.get(r.id)?.for !== r.updated_at)
    const next = () => {
      const r = queue.current.shift()
      if (!r) return
      busy.current++
      getItemProgress(r.id)
        .then(
          (item) => details.set(r.id, { for: r.updated_at, item }),
          () => {}, // the row still says which group it's in
        )
        .finally(() => {
          busy.current--
          if (!alive.current) return
          render((n) => n + 1)
          next()
        })
    }
    while (busy.current < 4 && queue.current.length) next()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])

  return new Map(wanted.map((r) => [r.id, details.get(r.id)?.item]))
}
const details = new Map<string, { for: string; item: Item }>()

function Card({ it, detail }: { it: Row; detail?: Item }) {
  const { tick, copyPrompt } = useActions()
  const { fresh } = useLive()
  const { place } = usePlace()
  const group = groupOf(it)
  const selected = place.item === it.id
  const cls = ['card', selected && 'selected', group === 'done' && 'closed', fresh.has(it.id) && 'fresh']

  return (
    <li className={cls.filter(Boolean).join(' ')} data-id={it.id} data-status={it.status}>
      <button
        type="button"
        className="check"
        aria-label={(group === 'done' ? 'Mark as not done: ' : 'Mark as done: ') + it.title}
        onClick={(e) => {
          focusNeighbour(e.currentTarget)
          tick(it)
        }}
      >
        {group === 'done' && <Icon name={it.status === 'cancelled' ? 'close' : 'check'} size={14} weight={3} />}
      </button>
      <div className="card-text">
        <div className="card-title">
          {/* The link covers the whole card (see .card-link in index.css). */}
          <Link
            className="card-link"
            href={itemUrl(it.id, place)}
            state={fromList}
            aria-current={selected ? 'true' : undefined}
            onClick={(e) => {
              // Opened with the keyboard: go on reading there.
              if (e.detail === 0 && !e.metaKey && !e.ctrlKey) focusWhenOpen()
            }}
          >
            {it.title}
          </Link>
          {it.kind === 'handoff' && (
            <span className="tag">{detail?.for ? `Handoff for ${friendlyName(detail.for)}` : 'Handoff'}</span>
          )}
        </div>
        {it.summary && (
          <div className="card-summary">
            <Inline text={it.summary} />
          </div>
        )}
        <StatusLine it={it} detail={detail} />
      </div>
      <button
        type="button"
        className="icon-button"
        aria-label={'Copy start prompt: ' + it.title}
        title="Copy start prompt"
        onClick={() => copyPrompt(it.id)}
      >
        <Icon name="copy" size={18} />
      </button>
    </li>
  )
}

function StatusLine({ it, detail }: { it: Row; detail?: Item }) {
  const g = groupOf(it)
  let text: React.ReactNode
  if (g === 'needs') {
    const asking = detail ? openQuestions(detail) : []
    const q = detail && !asking.length ? questionOf(detail) : undefined
    text = asking.length ? (
      <Inline text={questionsLine(asking)} />
    ) : q?.text ? (
      <Inline text={q.text} />
    ) : q ? (
      `${q.who} needs you`
    ) : (
      'Needs you'
    )
  } else if (g === 'running') {
    const p = detail && lastStep(detail)
    text = p ? `${describeStep(p).what}, ${ago(p.at)}` : `Started, ${ago(it.updated_at)}`
  } else if (it.status === 'cancelled') text = `Cancelled, ${ago(it.updated_at)}`
  else return null
  return (
    <div className={`card-status tint-${g}`}>
      <Icon name={g} size={14} weight={2} />
      <span>{text}</span>
    </div>
  )
}

/** The card is about to leave: keep the keyboard in the list. */
function focusNeighbour(button: HTMLElement) {
  const li = button.closest('li')
  const all = [...document.querySelectorAll<HTMLElement>('.cards > li')]
  const at = all.indexOf(li as HTMLElement)
  const next = all[at + 1] ?? all[at - 1]
  window.setTimeout(() => {
    if (!button.isConnected && document.activeElement === document.body)
      next?.querySelector<HTMLElement>('.check')?.focus({ preventScroll: true })
  }, 50)
}

// ---------- what happened lately ----------

const PAGE = 40

function Activity() {
  useClock()
  const { me } = useActions()
  const { problem } = useLive()
  const { place } = usePlace()
  const [pages, setPages] = useState(1)
  const f = {
    project_id: place.project && place.project !== NO_PROJECT ? place.project : undefined,
    session: place.session,
  }
  const res = useQuery(`activity${pages}${JSON.stringify(f)}`, async () => {
    const all: ActivityEntry[] = []
    for (let i = 0; i < pages; i++) {
      const part = await getActivity({ ...f, before: all.at(-1)?.at, limit: PAGE })
      all.push(...part)
      if (part.length < PAGE) return { all, more: false }
    }
    return { all, more: true }
  })
  const last = useRef(res.data)
  if (res.data) last.current = res.data
  const data = res.data ?? last.current

  if (!data) return problem || res.error ? <Down error={res.error} /> : <Loading>{null}</Loading>
  if (!data.all.length) return <p className="nothing">Nothing here right now.</p>
  return (
    <>
      <ol className="activity">
        {data.all.map((a, i) => (
          <li key={`${a.item_id}-${a.at}-${i}`}>
            <span className="activity-what">
              <strong>{authorName(a.author, me)}</strong>{' '}
              {a.type === 'context'
                ? 'changed the notes for the agent'
                : lower(describeStep({ at: a.at, author: a.author, step: a.step ?? '', note: a.note }).what)}
              {', '}
              <time className="muted" dateTime={a.at} title={fullTime(a.at)}>
                {ago(a.at)}
              </time>
            </span>
            <Link className="card-link" href={itemUrl(a.item_id, place)} state={fromList}>
              {a.item_title}
            </Link>
            {a.author.session_name && <span className="muted small clip">in “{a.author.session_name}”</span>}
          </li>
        ))}
      </ol>
      {data.more && (
        <button type="button" className="button show-more" onClick={() => setPages((n) => n + 1)}>
          Show more
        </button>
      )}
    </>
  )
}

const lower = (s: string) => (/^[A-Z][a-z]/.test(s) ? s[0].toLowerCase() + s.slice(1) : s)
