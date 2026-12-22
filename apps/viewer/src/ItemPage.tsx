import { diffLines } from 'diff'
import { useEffect, useState } from 'react'
import { Link } from 'wouter'
import { ApiError, contextAt, contextVersions, getItem, type Item } from './api'
import { AuthorName, ChatLink, Empty, Inline, KindMark, PriorityChip, ProgressChip, StatusChip } from './bits'
import { ago, fullTime, renderMarkdown, workSteps } from './format'
import { useLive, useLoad } from './live'
import { useAdvanced } from './mode'

export function ItemPage({ id }: { id: string }) {
  const res = useLoad(() => getItem(id), [id])
  const { fresh } = useLive()
  const advanced = useAdvanced()
  // Per item: peek at the details without switching the whole viewer.
  const [details, setDetails] = useState(false)

  if (res.error && !res.data) {
    if (res.error instanceof ApiError && res.error.status === 404)
      return (
        <Empty title="Item not found">
          <p className="muted">
            <span className="mono">{id}</span> doesn't exist, or was deleted. <Link href="/">Back to all items</Link>
          </p>
        </Empty>
      )
    return (
      <p className="error">
        Couldn't load {id}: {res.error.message}
      </p>
    )
  }
  const it = res.data
  if (!it) return <p className="muted">Loading…</p>
  if (!advanced) return <SimpleItem it={it} fresh={fresh.has(it.id)} details={details} setDetails={setDetails} />

  return (
    <article className={`item-page ${fresh.has(it.id) ? 'fresh' : ''}`}>
      <Link href="/" className="back small">
        ← All items
      </Link>
      <header>
        <h1>
          <KindMark kind={it.kind} /> {it.title}
        </h1>
        <div className="chips">
          <StatusChip status={it.status} />
          <PriorityChip priority={it.priority} />
          {it.tags?.map((t) => (
            <span key={t} className="chip tag">
              {t}
            </span>
          ))}
        </div>
        <Meta it={it} />
      </header>

      {it.summary && (
        <section className="summary">
          <h2>Summary</h2>
          <p>
            <Inline text={it.summary} />
          </p>
        </section>
      )}
      {it.notes?.trim() && (
        <section>
          <h2>Notes</h2>
          <p className="notes">{it.notes}</p>
        </section>
      )}

      <ContextSection it={it} />

      <Timeline it={it} />
    </article>
  )
}

/** The plain page: title, progress, priority, summary and notes. The rest is one click away. */
function SimpleItem({
  it,
  fresh,
  details,
  setDetails,
}: {
  it: Item
  fresh: boolean
  details: boolean
  setDetails: (v: boolean) => void
}) {
  return (
    <article className={`item-page simple ${fresh ? 'fresh' : ''}`}>
      <Link href="/" className="back small">
        ← All to-dos
      </Link>
      <header>
        <h1>{it.title}</h1>
        <div className="chips">
          <ProgressChip status={it.status} steps={workSteps(it.progress)} />
          <PriorityChip priority={it.priority} />
          <span className="muted small">Updated {ago(it.updated_at)}</span>
        </div>
      </header>

      {it.summary && (
        <section className="summary">
          <p>
            <Inline text={it.summary} />
          </p>
        </section>
      )}
      {it.notes?.trim() && (
        <section>
          <h2>Notes</h2>
          <p className="notes">{it.notes}</p>
        </section>
      )}

      <button className="details-toggle" onClick={() => setDetails(!details)} aria-expanded={details}>
        {details ? 'Hide advanced details' : 'Advanced details'}
      </button>
      {details && (
        <div className="advanced-details">
          <div className="chips">
            <StatusChip status={it.status} />
            {it.kind === 'handoff' && <span className="chip">Handoff</span>}
            {it.tags?.map((t) => (
              <span key={t} className="chip tag">
                {t}
              </span>
            ))}
          </div>
          <Meta it={it} />
          <ContextSection it={it} />
          <Timeline it={it} />
        </div>
      )}
    </article>
  )
}

function Timeline({ it }: { it: Item }) {
  return (
    <section>
      <h2>Progress</h2>
      <ol className="timeline">
        {it.progress?.map((p, i) => (
          <li key={i} className={p.step === 'done' ? 'step-done' : ''}>
            <div className="timeline-head">
              <AuthorName author={p.author} /> <strong>{p.step}</strong>
              <time className="muted small" dateTime={p.at} title={fullTime(p.at)}>
                {ago(p.at)}
              </time>
            </div>
            {p.note && <p className="timeline-note">{p.note}</p>}
          </li>
        ))}
      </ol>
    </section>
  )
}

function Meta({ it }: { it: Item }) {
  return (
    <dl className="meta small">
      <div>
        <dt>Id</dt>
        <dd className="mono">{it.id}</dd>
      </div>
      {it.project && (
        <div>
          <dt>Project</dt>
          <dd>
            <Link href={`/?project=${it.project.id}`}>{it.project.name}</Link>
            {it.project.git_remote && <span className="muted"> · {it.project.git_remote}</span>}
          </dd>
        </div>
      )}
      {it.for && (
        <div>
          <dt>For</dt>
          <dd>{it.for}</dd>
        </div>
      )}
      <div>
        <dt>Created</dt>
        <dd title={fullTime(it.created_at)}>
          {ago(it.created_at)} by <AuthorName author={it.created_by} />
          <ChatLink author={it.created_by} />
        </dd>
      </div>
      <div>
        <dt>Updated</dt>
        <dd title={fullTime(it.updated_at)}>
          {ago(it.updated_at)} by <AuthorName author={it.updated_by} />
        </dd>
      </div>
    </dl>
  )
}

function ContextSection({ it }: { it: Item }) {
  const [history, setHistory] = useState(false)
  return (
    <section className="context">
      <div className="section-head">
        <h2>Context {it.context_version > 0 && <span className="muted">v{it.context_version}</span>}</h2>
        {it.context_version > 1 && (
          <button className="link" onClick={() => setHistory((h) => !h)}>
            {history ? 'Hide history' : `History (${it.context_version} versions)`}
          </button>
        )}
      </div>
      {history ? (
        <ContextHistory id={it.id} latest={it.context_version} />
      ) : it.context?.trim() ? (
        <div className="markdown" dangerouslySetInnerHTML={{ __html: renderMarkdown(it.context) }} />
      ) : (
        <p className="muted">No context saved.</p>
      )}
    </section>
  )
}

function ContextHistory({ id, latest }: { id: string; latest: number }) {
  const versions = useLoad(() => contextVersions(id), [id, latest])
  const [selected, setSelected] = useState(latest)
  const [mode, setMode] = useState<'changes' | 'full'>('changes')
  const [texts, setTexts] = useState<{ cur?: string; prev?: string }>({})

  useEffect(() => setSelected(latest), [latest])
  useEffect(() => {
    let cancelled = false
    Promise.all([contextAt(id, selected), selected > 1 ? contextAt(id, selected - 1) : Promise.resolve('')]).then(
      ([cur, prev]) => !cancelled && setTexts({ cur, prev }),
    )
    return () => {
      cancelled = true
    }
  }, [id, selected])

  return (
    <div className="history">
      <ol className="versions">
        {[...(versions.data ?? [])].reverse().map((v) => (
          <li key={v.version}>
            <button className={v.version === selected ? 'active' : ''} onClick={() => setSelected(v.version)}>
              <strong>v{v.version}</strong> <AuthorName author={v.author} />
              <span className="muted small">{ago(v.created_at)}</span>
            </button>
          </li>
        ))}
      </ol>
      <div className="version-body">
        <div className="tabs small">
          <button className={mode === 'changes' ? 'active' : ''} onClick={() => setMode('changes')}>
            Changes in v{selected}
          </button>
          <button className={mode === 'full' ? 'active' : ''} onClick={() => setMode('full')}>
            Full text
          </button>
        </div>
        {texts.cur === undefined ? (
          <p className="muted">Loading…</p>
        ) : mode === 'full' ? (
          <div className="markdown" dangerouslySetInnerHTML={{ __html: renderMarkdown(texts.cur) }} />
        ) : (
          <pre className="diff">
            {diffLines(withNewline(texts.prev ?? ''), withNewline(texts.cur)).map((part, i) => (
              <span key={i} className={part.added ? 'add' : part.removed ? 'del' : 'same'}>
                {part.value}
              </span>
            ))}
          </pre>
        )}
      </div>
    </div>
  )
}

// Compare whole lines: a last line without a newline would otherwise show
// as changed when text is appended after it.
const withNewline = (s: string) => (s === '' || s.endsWith('\n') ? s : s + '\n')
