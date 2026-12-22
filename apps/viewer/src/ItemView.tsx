import { diffLines } from 'diff'
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Link } from 'wouter'
import { ApiError, contextAt, contextVersions, errorText, getItem, type Author, type Item, type ProgressEntry } from './api'
import { useActions } from './actions'
import { Inline, Loading, Notice } from './bits'
import { readDraft, saveDraft } from './drafts'
import { takeFocus } from './focus'
import { ago, chars, fullTime, renderMarkdown } from './format'
import { Icon } from './icons'
import { Down } from './List'
import { useClock, useLive, useQuery } from './live'
import { itemUrl, listUrl, usePlace, views } from './urls'
import {
  authorName,
  describeStep,
  friendlyName,
  isAnswered,
  isClosed,
  questionOf,
  statusLabel,
  whoHas,
} from './words'

export const itemKey = (id: string) => 'item' + id

/** One to-do, beside the list or as a page. */
export function ItemView({ id, beside }: { id: string; beside: boolean }) {
  useClock()
  const { place, leave, list } = usePlace()
  const { statusOf, me, tick, copyPrompt, show, copy } = useActions()
  const { problem } = useLive()
  const res = useQuery(itemKey(id), () => getItem(id))
  const it = res.data
  const status = it && statusOf(it)
  const H = beside ? 'h2' : 'h1'

  useEffect(() => {
    if (!it) return
    document.title = `${it.title} · To-do for AI`
  }, [it])

  const top = (
    <div className="item-top">
      {beside ? (
        <Link href={itemUrl(id, place, true)}>Open as a page</Link>
      ) : (
        <Link
          href={list}
          className="back"
          onClick={(e) => {
            if (e.metaKey || e.ctrlKey || e.shiftKey) return
            e.preventDefault()
            leave()
          }}
        >
          <Icon name="back" weight={2} />
          {views[place.view].label}
        </Link>
      )}
      {beside && (
        <Link href={list} className="close" aria-label="Close" title="Close" onClick={() => focusCard(id)}>
          <Icon name="close" size={18} />
        </Link>
      )}
    </div>
  )
  const frame = (children: ReactNode) =>
    beside ? (
      <aside className="item beside" aria-label="Selected to-do">
        {top}
        {children}
      </aside>
    ) : (
      <article className="item page">
        {top}
        {children}
      </article>
    )

  const gone = res.error instanceof ApiError && res.error.status === 404
  if (gone || status === 'deleted')
    return frame(
      <Notice icon="info" title={it ? 'This to-do was deleted' : 'No such to-do'}>
        <p>{it ? it.title : `${id} doesn’t exist, or was deleted.`}</p>
        <Link className="button" href={list}>
          Back to the list
        </Link>
      </Notice>,
    )
  if (!it || !status) {
    if (problem || res.error) return frame(<Down error={res.error} />)
    return frame(
      <Loading>
        <div className="skeleton" aria-hidden="true">
          <span className="line title" />
          <span className="line" style={{ width: '55%' }} />
          <span className="line" />
          <span className="line" style={{ width: '80%' }} />
        </div>
      </Loading>,
    )
  }

  const shown: Item = { ...it, status }
  return frame(
    <>
      <H className="item-title" tabIndex={-1} ref={takeFocus}>
        {it.title}
      </H>
      <p className="muted">
        {statusLabel(status)}, {whoHas(shown, me)}, {it.project?.name ?? 'No project'}
      </p>
      {it.kind === 'handoff' && (
        <p>
          <span className="tag">Handoff{it.for && ` for ${friendlyName(it.for)}`}</span>
        </p>
      )}
      {it.summary && (
        <p className="summary">
          <Inline text={it.summary} />
        </p>
      )}
      <div className="buttons">
        <button type="button" className="button primary" onClick={() => copyPrompt(id)}>
          <Icon name="copy" />
          Copy prompt
        </button>
        <button type="button" className="button" onClick={() => tick(shown)}>
          {isClosed(status) ? 'Mark as not done' : 'Mark as done'}
        </button>
        <button type="button" className="button" onClick={() => show({ kind: 'edit', id })}>
          Edit
        </button>
      </div>

      {status === 'blocked' && <Question it={it} />}
      {isAnswered(shown) && (
        <p className="answered">Your answer is saved. The agent reads it when you give it the start prompt.</p>
      )}
      {it.notes?.trim() && (
        <section>
          <h3>Notes</h3>
          <p className="pre">{it.notes.trim()}</p>
        </section>
      )}

      <Progress it={it} />
      <div className="folds">
        {(it.context_version > 0 || !!it.context?.trim()) && (
          <Fold label="Notes for the agent">
            <AgentNotes it={it} />
          </Fold>
        )}
        <Fold label="Details">
          <Details it={it} />
        </Fold>
      </div>
      <button type="button" className="id" title="Copy the ID" aria-label={`Copy the ID ${id}`} onClick={() => copy(id)}>
        {id} <Icon name="copy" size={14} />
      </button>
    </>,
  )
}

function focusCard(id: string) {
  window.setTimeout(() =>
    document.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"] .card-link`)?.focus({ preventScroll: true }),
  )
}

// ---------- the agent's question ----------

const MAX_NOTE = 4000

function Question({ it }: { it: Item }) {
  const { answer } = useActions()
  const q = questionOf(it)
  const draft = 'answer.' + it.id
  const [text, setText] = useState(() => readDraft(draft))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()
  const field = useRef<HTMLTextAreaElement>(null)

  useLayoutEffect(() => {
    // Grow with the text.
    const f = field.current!
    f.style.height = 'auto'
    f.style.height = Math.min(f.scrollHeight + 2, 240) + 'px'
  }, [text])

  const send = async () => {
    const t = text.trim()
    if (busy) return
    if (!t) return field.current?.focus()
    if (chars(t) > MAX_NOTE) return setError(`That’s ${chars(t)} characters. The most is ${MAX_NOTE}.`)
    setBusy(true)
    setError(undefined)
    try {
      saveDraft(draft, '')
      await answer(it.id, t)
    } catch (e) {
      saveDraft(draft, text)
      setError(errorText(e))
    }
    setBusy(false)
  }

  return (
    <form
      className="question"
      onSubmit={(e) => {
        e.preventDefault()
        void send()
      }}
    >
      <div className="question-who">
        <Icon name="needs" weight={2} />
        {q.text ? `${q.who} is asking` : `${q.who} needs you`}
      </div>
      {q.text && (
        <p className="question-text">
          <Inline text={q.text} />
        </p>
      )}
      <div className="question-row">
        <textarea
          ref={field}
          rows={1}
          aria-label="Your answer"
          aria-describedby={error ? 'answer-error' : undefined}
          placeholder="Write an answer"
          value={text}
          readOnly={busy}
          onChange={(e) => {
            setText(e.target.value)
            saveDraft(draft, e.target.value)
          }}
          onKeyDown={(e) => {
            // Return sends, Shift-Return starts a new line. Not while an
            // input method is composing (Safari reports that as key 229).
            if (e.key !== 'Enter' || e.shiftKey || e.nativeEvent.isComposing || e.keyCode === 229) return
            e.preventDefault()
            void send()
          }}
        />
        <button type="submit" className="button primary" aria-disabled={busy}>
          {busy ? 'Sending' : 'Send'}
        </button>
      </div>
      {error && (
        <p className="error" id="answer-error" role="alert">
          {error}
        </p>
      )}
    </form>
  )
}

// ---------- progress ----------

const FIRST_STEPS = 6

function Progress({ it }: { it: Item }) {
  const { me } = useActions()
  const [all, setAll] = useState(false)
  const steps = [...(it.progress ?? [])].reverse()
  // Hiding a single one would save no room.
  const cut = !all && steps.length > FIRST_STEPS + 1
  return (
    <section>
      <h3>Progress</h3>
      <ol className="steps">
        {(cut ? steps.slice(0, FIRST_STEPS) : steps).map((p) => (
          <Step key={p.at + p.step} p={p} me={me} />
        ))}
      </ol>
      {cut && (
        <button type="button" className="link" onClick={() => setAll(true)}>
          Show all {steps.length} steps
        </button>
      )}
    </section>
  )
}

function Step({ p, me }: { p: ProgressEntry; me: string }) {
  const d = describeStep(p)
  return (
    <li>
      <div>
        <Inline text={d.what} />
        {d.note && (
          <span className="step-note pre">
            <Inline text={d.note} />
          </span>
        )}
        <span className="step-who" title={p.author.session_name && `Chat: ${p.author.session_name}`}>
          {authorName(p.author, me)},{' '}
          <time dateTime={p.at} title={fullTime(p.at)}>
            {ago(p.at, true)}
          </time>
        </span>
      </div>
    </li>
  )
}

// ---------- further down ----------

function Fold({ label, children }: { label: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  return (
    <section className="fold">
      <h3>
        <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {label}
          <span className="fold-word">{open ? 'Hide' : 'Show'}</span>
        </button>
      </h3>
      {open && <div className="fold-body">{children}</div>}
    </section>
  )
}

function Markdown({ text }: { text: string }) {
  // Sanitized in renderMarkdown: agents write this.
  return <div className="markdown" dangerouslySetInnerHTML={{ __html: renderMarkdown(text) }} />
}

function AgentNotes({ it }: { it: Item }) {
  const [history, setHistory] = useState(false)
  return (
    <>
      {history ? (
        <NotesHistory id={it.id} latest={it.context_version} />
      ) : it.context?.trim() ? (
        <Markdown text={it.context} />
      ) : (
        <p className="muted">These notes were cleared.</p>
      )}
      {it.context_version > 1 && (
        <button type="button" className="link" onClick={() => setHistory(!history)}>
          {history ? 'Back to the notes' : `See all ${it.context_version} versions`}
        </button>
      )}
    </>
  )
}

function NotesHistory({ id, latest }: { id: string; latest: number }) {
  const { me } = useActions()
  const versions = useQuery(`versions${id}`, () => contextVersions(id))
  const [picked, setPicked] = useState<number>()
  const [mode, setMode] = useState<'changes' | 'full'>('changes')
  const v = picked ?? latest
  const texts = useQuery(`version${id}/${v}`, async () => {
    const [text, before] = await Promise.all([contextAt(id, v), v > 1 ? contextAt(id, v - 1) : ''])
    return { text, before }
  })

  return (
    <div className="history">
      <label className="field">
        <span>Version</span>
        <select value={v} onChange={(e) => setPicked(Number(e.target.value))}>
          {[...(versions.data ?? [])].reverse().map((i) => (
            <option key={i.version} value={i.version}>
              {i.version}, {authorName(i.author, me)}, {ago(i.created_at, true)}
            </option>
          ))}
        </select>
      </label>
      <div className="segments" role="group" aria-label="Show">
        <button type="button" aria-pressed={mode === 'changes'} onClick={() => setMode('changes')}>
          What changed
        </button>
        <button type="button" aria-pressed={mode === 'full'} onClick={() => setMode('full')}>
          Full text
        </button>
      </div>
      {!texts.data ? (
        <p className="muted">{texts.error ? errorText(texts.error) : 'Loading'}</p>
      ) : mode === 'full' ? (
        <Markdown text={texts.data.text} />
      ) : (
        <div className="diff">
          {diffLines(withNewline(texts.data.before), withNewline(texts.data.text)).flatMap((part, i) =>
            part.value
              .replace(/\n$/, '')
              .split('\n')
              .map((line, j) => (
                <div key={`${i}.${j}`} className={part.added ? 'add' : part.removed ? 'del' : undefined}>
                  <span className="diff-mark">{part.added ? '+' : part.removed ? '−' : ' '}</span>
                  {part.added && <span className="offscreen">Added: </span>}
                  {part.removed && <span className="offscreen">Removed: </span>}
                  <span>{line || '\u00a0'}</span>
                </div>
              )),
          )}
        </div>
      )}
    </div>
  )
}

// Compare whole lines: a last line without a newline would otherwise show
// as changed when text is appended after it.
const withNewline = (s: string) => (s === '' || s.endsWith('\n') ? s : s + '\n')

const priorities = { high: 'High', normal: 'Normal', low: 'Low' }

function Details({ it }: { it: Item }) {
  const { me, copy } = useActions()
  const by = (a: Author) => authorName(a, me).replace(/^You$/, 'you')
  // Every chat that worked on this, newest first.
  const chats = new Map<string, { name?: string; agent: string }>()
  for (const a of [...(it.progress ?? []).map((p) => p.author).reverse(), it.created_by])
    if (a.session_id && !chats.has(a.session_id)) chats.set(a.session_id, { name: a.session_name, agent: a.name })

  return (
    <dl className="details">
      <dt>Priority</dt>
      <dd>{priorities[it.priority]}</dd>
      <dt>Project</dt>
      <dd>
        {it.project ? (
          <>
            <Link href={listUrl({ view: 'overview', project: it.project.id })}>{it.project.name}</Link>
            {it.project.git_remote && <div className="muted small">{it.project.git_remote}</div>}
          </>
        ) : (
          'No project'
        )}
      </dd>
      {it.for && (
        <>
          <dt>For</dt>
          <dd>{friendlyName(it.for)}</dd>
        </>
      )}
      {!!it.tags?.length && (
        <>
          <dt>Tags</dt>
          <dd className="tags">
            {it.tags.map((t) => (
              <span key={t} className="tag">
                {t}
              </span>
            ))}
          </dd>
        </>
      )}
      <dt>Created</dt>
      <dd title={fullTime(it.created_at)}>
        {ago(it.created_at)} by {by(it.created_by)}
      </dd>
      <dt>Updated</dt>
      <dd title={fullTime(it.updated_at)}>
        {ago(it.updated_at)} by {by(it.updated_by)}
      </dd>
      {chats.size > 0 && (
        <>
          <dt>{chats.size > 1 ? 'Chats' : 'Chat'}</dt>
          <dd>
            {[...chats].map(([id, c]) => (
              <div key={id} className="chat">
                <Link href={listUrl({ view: 'all', session: id })} title="Everything this chat created or changed">
                  {c.name || id}
                </Link>
                {/* Only a plain id is safe to put in a command. */}
                {c.agent === 'claude-code' && /^[\w-]+$/.test(id) && (
                  <button type="button" className="link small" onClick={() => copy(`claude --resume ${id}`)}>
                    Copy resume command
                  </button>
                )}
              </div>
            ))}
          </dd>
        </>
      )}
    </dl>
  )
}
