import { Link, useLocation, useSearch } from 'wouter'
import { listItems, type ItemSummary, type ListFilter, type Status } from './api'
import { Empty, Inline, KindMark, PriorityChip, ProgressChip, ReadMore, StatusChip } from './bits'
import { ago } from './format'
import { useLive, useLoad } from './live'
import { useAdvanced } from './mode'

const views: { key: string; label: string; filter: Partial<ListFilter> }[] = [
  { key: 'open', label: 'Open', filter: {} },
  { key: 'active', label: 'In progress', filter: { status: ['in_progress', 'picked_up'] as Status[] } },
  { key: 'blocked', label: 'Blocked', filter: { status: ['blocked'] } },
  { key: 'done', label: 'Done', filter: { status: ['done', 'cancelled'] } },
  { key: 'all', label: 'All', filter: { include_done: true } },
]

export function ItemList() {
  const search = useSearch()
  const [, navigate] = useLocation()
  const params = new URLSearchParams(search)
  const view = views.find((v) => v.key === params.get('view')) ?? views[0]
  const filter: ListFilter = {
    ...view.filter,
    project_id: params.get('project') ?? undefined,
    kind: (params.get('kind') as ListFilter['kind']) ?? undefined,
    q: params.get('q') ?? undefined,
    session: params.get('session') ?? undefined,
    limit: 100,
  }
  const res = useLoad(() => listItems(filter), [search])
  const { fresh } = useLive()
  const advanced = useAdvanced()

  const setView = (key: string) => {
    const p = new URLSearchParams(search)
    if (key === 'open') p.delete('view')
    else p.set('view', key)
    navigate('/?' + p.toString())
  }

  const scope = res.data?.project?.name ?? (filter.kind === 'handoff' ? 'Handoffs' : 'All items')
  return (
    <section className="list">
      <header className="list-head">
        <h1>{scope}</h1>
        <div className="tabs" role="tablist">
          {views.map((v) => (
            <button
              key={v.key}
              role="tab"
              aria-selected={v.key === view.key}
              className={v.key === view.key ? 'active' : ''}
              onClick={() => setView(v.key)}
            >
              {v.label}
            </button>
          ))}
        </div>
      </header>

      {filter.q && (
        <p className="muted small">
          Matching “{filter.q}” · <Link href={'/?' + without(search, 'q')}>clear search</Link>
        </p>
      )}

      {filter.session && (
        <p className="muted small">
          Created or changed by one chat (<span className="mono">{filter.session}</span>) ·{' '}
          <Link href={'/?' + without(search, 'session')}>show all</Link>
        </p>
      )}

      {res.error && !res.data && <p className="error">Couldn't load items: {res.error.message}</p>}
      {res.data && res.data.items.length === 0 && (
        <Empty title="Nothing here">
          <p className="muted">
            Ask an agent to save something for later, for example “save this as a to-do for later”. It shows up here as
            soon as it's created.
          </p>
        </Empty>
      )}

      <ul className={advanced ? 'items' : 'items simple'}>
        {res.data?.items.map((it) =>
          advanced ? (
            <AdvancedRow key={it.id} it={it} fresh={fresh.has(it.id)} />
          ) : (
            <SimpleRow key={it.id} it={it} fresh={fresh.has(it.id)} />
          ),
        )}
      </ul>
      {res.data?.next_cursor && (
        <p className="muted small">Showing the 100 most recently changed. Use search to narrow down.</p>
      )}
    </section>
  )
}

/** A plain to-do row: title, short summary with "Read more", progress and priority. */
function SimpleRow({ it, fresh }: { it: ItemSummary; fresh: boolean }) {
  const closed = it.status === 'done' || it.status === 'cancelled'
  return (
    <li className={`${fresh ? 'fresh' : ''} ${closed ? 'closed' : ''}`}>
      <Link href={`/items/${it.id}`} className="item-line">
        <span className="item-title">{it.title}</span>
        <PriorityChip priority={it.priority} />
        <ProgressChip status={it.status} steps={it.steps} />
      </Link>
      {it.summary && (
        <ReadMore className="item-summary">
          <Inline text={it.summary} />
        </ReadMore>
      )}
    </li>
  )
}

/** Everything: kind, status, id, project and when it last changed. */
function AdvancedRow({ it, fresh }: { it: ItemSummary; fresh: boolean }) {
  return (
    <li className={fresh ? 'fresh' : ''}>
      <Link href={`/items/${it.id}`}>
        <div className="item-line">
          <KindMark kind={it.kind} />
          <span className="item-title">{it.title}</span>
          <PriorityChip priority={it.priority} />
          <StatusChip status={it.status} />
        </div>
        {it.summary && (
          <p className="item-summary">
            <Inline text={it.summary} />
          </p>
        )}
        <div className="item-meta muted small">
          <span className="mono">{it.id}</span>
          {it.project && <span>{it.project}</span>}
          <span>updated {ago(it.updated_at)}</span>
        </div>
      </Link>
    </li>
  )
}

function without(search: string, key: string) {
  const p = new URLSearchParams(search)
  p.delete(key)
  return p.toString()
}
