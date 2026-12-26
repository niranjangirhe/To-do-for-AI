import { diffLines } from 'diff'
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Link } from 'wouter'
import {
  ApiError,
  contextAt,
  contextVersions,
  errorText,
  getItem,
  type Author,
  type ContextVersionInfo,
  type Item,
  type Kind,
  type LinkedItem,
  type Question,
} from './api'
import { useActions } from './actions'
import { Inline, Loading, Notice } from './bits'
import { readDraft, saveDraft } from './drafts'
import { focusCard, takeFocus } from './focus'
import { ago, chars, fullTime, renderMarkdown } from './format'
import { Icon } from './icons'
import { Down } from './List'
import { useClock, useLive, useQuery } from './live'
import { itemUrl, listUrl, placeLabel, usePlace } from './urls'
import {
  answeredBy,
  authorName,
  by,
  chatOf,
  contextChanged,
  describeStep,
  friendlyName,
  isAnswered,
  isClosed,
  isLong,
  itemStatusLabel,
  openQuestions,
  PROGRESS_SHOWN,
  questionOf,
  relationLabel,
  statusWords,
  timeline,
  whoHas,
  type TimelineEntry,
} from './words'

export const itemKey = (id: string) => 'item' + id

/** One to-do, beside the list or as a page. */
export function ItemView({ id, beside }: { id: string; beside: boolean }) {
  useClock()
  const { place, leave, list } = usePlace()
  const { statusOf, me, tick, copyPrompt, show } = useActions()
  const { problem } = useLive()
  const res = useQuery(itemKey(id), () => getItem(id))
  // Asked for together with the to-do, so Progress is complete at once.
  const versions = useVersions(id)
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
          {placeLabel(place)}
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
        <div className="item-scroll">{children}</div>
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
  const asking = openQuestions(it)
  const earlier = (it.questions ?? []).filter((q) => q.status !== 'open')
  return frame(
    <>
      <H className="item-title" tabIndex={-1} ref={takeFocus}>
        {it.title}
      </H>
      <p className="muted">
        {statusWords(shown)}, {whoOrHandoff(shown, me)}, {it.project?.name ?? 'No project'}
      </p>
      <Facts it={it} />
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

      {!isClosed(status) && asking.map((q) => <Ask key={q.id} it={it} q={q} />)}
      {/* Blocked without a question of its own: the last thing the agent said. */}
      {status === 'blocked' && asking.length === 0 && <Ask it={it} />}
      {isAnswered(shown) && (
        <p className="answered">Your answer is saved. The agent reads it when you give it the start prompt.</p>
      )}
      {it.notes?.trim() && (
        <section>
          <h3>Notes</h3>
          <LongNotes text={it.notes.trim()} />
        </section>
      )}
      {earlier.length > 0 && (
        <section>
          <h3>{asking.length > 0 ? 'Earlier questions' : 'Questions'}</h3>
          <ul className="asked">
            {earlier.map((q) => (
              <Asked key={q.id} it={it} q={q} canChange={!isClosed(status)} />
            ))}
          </ul>
        </section>
      )}
      {!!it.links?.length && <Links links={it.links} />}

      {(versions.data || versions.error) && <Progress it={it} versions={versions.data ?? []} />}
      <div className="folds">
        {(it.context_version > 0 || !!it.context?.trim()) && (
          <Fold label="Context" copy={it.context?.trim() ? it.context : undefined}>
            <AgentNotes it={it} />
          </Fold>
        )}
        <Fold label="Details">
          <Details it={it} />
        </Fold>
      </div>
    </>,
  )
}

const useVersions = (id: string) => useQuery(`versions${id}`, () => contextVersions(id))

function whoOrHandoff(it: Item, me: string) {
  const who = whoHas(it, me)
  return it.kind === 'handoff' ? `Handoff for ${who === 'Me' || who === 'Any agent' ? who.toLowerCase() : who}` : who
}

/** What is looked up most: the ID to copy, priority and tags, the last change. */
function Facts({ it }: { it: Item }) {
  const { copy } = useActions()
  return (
    <div className="facts">
      <div>
        <button type="button" className="id" title="Copy the ID" aria-label={`Copy the ID ${it.id}`} onClick={() => copy(it.id)}>
          {it.id} <Icon name="copy" size={14} />
        </button>{' '}
        <span>
          {priorities[it.priority]} priority{!!it.tags?.length && ` · Tags: ${it.tags.join(', ')}`}
        </span>
      </div>
      <Did what="Last changed" who={it.updated_by} at={it.updated_at} />
    </div>
  )
}

/** "Last changed by Claude Code, 5 min ago" */
function Did({ what, who, at }: { what: string; who: Author; at: string }) {
  const { me } = useActions()
  return (
    <div className="did">
      {what} {by(who, me)}, <When at={at} />
    </div>
  )
}

const When = ({ at }: { at: string }) => (
  <time dateTime={at} title={fullTime(at)}>
    {ago(at, true)}
  </time>
)

// ---------- long text ----------

function More({ open, set }: { open: boolean; set: (open: boolean) => void }) {
  return (
    <button type="button" className="link small more" aria-expanded={open} onClick={() => set(!open)}>
      {open ? 'Show less' : 'Show more'}
    </button>
  )
}

/** Plain text; five lines of it when it is long. */
function LongText({ text, className = '' }: { text: string; className?: string }) {
  const [open, setOpen] = useState(false)
  const long = isLong(text)
  return (
    <>
      <div className={`pre ${long && !open ? 'cut' : ''} ${className}`}>
        <Inline text={text} />
      </div>
      {long && <More open={open} set={setOpen} />}
    </>
  )
}

/** The person's notes: the height of five lines when they are long. */
function LongNotes({ text }: { text: string }) {
  const [open, setOpen] = useState(false)
  const long = isLong(text)
  return (
    <>
      {/* Links in the part that is cut off can't be reached with Tab. */}
      <div className={long && !open ? 'cut-notes' : undefined} onFocus={() => long && setOpen(true)}>
        <Markdown text={text} breaks />
      </div>
      {long && <More open={open} set={setOpen} />}
    </>
  )
}

// ---------- the agents' questions ----------

const MAX_NOTE = 4000

/**
 * One question with a box for its answer. Without `q`, the to-do is blocked
 * and has no question of its own: the answer then goes into its progress.
 * With `change`, the question is answered already and gets a new answer.
 */
function Ask({ it, q, change }: { it: Item; q?: Question; change?: { done: () => void } }) {
  const { answer, answerQuestion } = useActions()
  const guess = q ? undefined : questionOf(it)
  const who = q ? friendlyName(q.asked_by.name) : guess!.who
  const asked = q ? q.question : guess!.text
  const draft = 'answer.' + (q?.id ?? it.id)
  const [text, setText] = useState(() => readDraft(draft) || (change ? (q?.answer ?? '') : ''))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()
  const field = useRef<HTMLTextAreaElement>(null)
  const errorId = 'answer-error-' + (q?.id ?? it.id)

  useLayoutEffect(() => {
    // Grow with the text.
    const f = field.current!
    f.style.height = 'auto'
    f.style.height = Math.min(f.scrollHeight + 2, 240) + 'px'
  }, [text])
  useEffect(() => {
    if (change) field.current?.focus()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const send = async () => {
    const t = text.trim()
    if (busy) return
    if (!t) return field.current?.focus()
    if (chars(t) > MAX_NOTE) return setError(`That’s ${chars(t)} characters. The most is ${MAX_NOTE}.`)
    setBusy(true)
    setError(undefined)
    try {
      saveDraft(draft, '')
      if (q) await answerQuestion(it.id, q.id, t)
      else await answer(it.id, t)
      change?.done()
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
        {change ? `${who} asked` : asked ? `${who} is asking` : 'Waiting for you'}
      </div>
      {asked && (
        <p className="question-text">
          <Inline text={asked} />
        </p>
      )}
      <div className="question-row">
        <textarea
          ref={field}
          rows={1}
          aria-label={asked ? `Your answer to: ${asked}` : 'Your answer'}
          aria-describedby={error ? errorId : undefined}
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
        {change && (
          <button
            type="button"
            className="button"
            onClick={() => {
              saveDraft(draft, '')
              change.done()
            }}
          >
            Cancel
          </button>
        )}
      </div>
      {error && (
        <p className="error" id={errorId} role="alert">
          {error}
        </p>
      )}
    </form>
  )
}

/** A question that is answered, or was closed without an answer. */
function Asked({ it, q, canChange }: { it: Item; q: Question; canChange: boolean }) {
  const { me } = useActions()
  const [changing, setChanging] = useState(false)
  if (changing)
    return (
      <li>
        <Ask it={it} q={q} change={{ done: () => setChanging(false) }} />
      </li>
    )
  return (
    <li>
      <LongText text={q.question} className="asked-question" />
      {q.status === 'answered' ? (
        <>
          <LongText text={q.answer ?? ''} className="asked-answer" />
          <span className="step-who">
            {answeredBy(q, me)}
            {q.answered_at && (
              <>
                , <When at={q.answered_at} />
              </>
            )}
            {canChange && (
              <>
                {' · '}
                <button type="button" className="link small" onClick={() => setChanging(true)}>
                  Change answer
                </button>
              </>
            )}
          </span>
        </>
      ) : (
        <span className="step-who">
          Closed without an answer
          {q.closed_at && (
            <>
              , <When at={q.closed_at} />
            </>
          )}
        </span>
      )}
    </li>
  )
}

// ---------- linked to-dos ----------

function Links({ links }: { links: LinkedItem[] }) {
  const { place } = usePlace()
  return (
    <section>
      <h3>Linked to-dos</h3>
      <ul className="links">
        {links.map((l) => (
          <li key={l.relation + l.id}>
            <span className="links-how">{relationLabel[l.relation]}</span>
            <div>
              <Link href={itemUrl(l.id, place, place.full)}>{l.title}</Link>
              {l.created_by && l.created_at && <Did what="Added" who={l.created_by} at={l.created_at} />}
            </div>
            <span className="links-status">{itemStatusLabel(l)}</span>
          </li>
        ))}
      </ul>
    </section>
  )
}

// ---------- progress ----------

function Progress({ it, versions }: { it: Item; versions: ContextVersionInfo[] }) {
  const [all, setAll] = useState(false)
  const entries = timeline(it, versions)
  if (!entries.length) return null
  return (
    <section>
      <h3>Progress</h3>
      <ol className="steps">
        {(all ? entries : entries.slice(0, PROGRESS_SHOWN)).map((e) => (
          <Step key={e.key} e={e} kind={it.kind} />
        ))}
      </ol>
      {entries.length > PROGRESS_SHOWN && <More open={all} set={setAll} />}
    </section>
  )
}

/** "Started by Claude Code", the chat it came from, and what was noted. */
function Step({ e, kind }: { e: TimelineEntry; kind: Kind }) {
  const { me } = useActions()
  const d = e.isContext ? { what: contextChanged } : describeStep(e, kind)
  const chat = chatOf(e.author)
  return (
    <li>
      <div>
        <Inline text={d.what} /> <span className="muted">{by(e.author, me)}</span>
        {chat && <span className="step-who">{chat}</span>}
        {d.note && <LongText text={d.note} className="step-note" />}
      </div>
      <span className="step-when">
        <When at={e.at} />
      </span>
    </li>
  )
}

// ---------- further down ----------

/** `copy` is all of its text, to be copied without opening it. */
function Fold({ label, copy, children }: { label: string; copy?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  const { copy: toClipboard } = useActions()
  return (
    <section className="fold">
      <div className="fold-head">
        <h3>
          <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
            {label}
          </button>
        </h3>
        {copy !== undefined && (
          <button
            type="button"
            className="link"
            aria-label={`Copy the ${label.toLowerCase()}`}
            title={`Copy the whole ${label.toLowerCase()} as Markdown`}
            onClick={() => toClipboard(copy)}
          >
            Copy
          </button>
        )}
        {/* The same as the title, which the keyboard and screen readers use. */}
        <button type="button" className="link" tabIndex={-1} aria-hidden="true" onClick={() => setOpen(!open)}>
          {open ? 'Hide' : 'Show'}
        </button>
      </div>
      {open && <div className="fold-body">{children}</div>}
    </section>
  )
}

function Markdown({ text, breaks }: { text: string; breaks?: boolean }) {
  // Sanitized in renderMarkdown: agents write this.
  return <div className="markdown" dangerouslySetInnerHTML={{ __html: renderMarkdown(text, breaks) }} />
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
        <p className="muted">The context was cleared.</p>
      )}
      {it.context_version > 1 && (
        <button type="button" className="link" onClick={() => setHistory(!history)}>
          {history ? 'Back to the context' : `Earlier versions (${it.context_version - 1})`}
        </button>
      )}
    </>
  )
}

function NotesHistory({ id, latest }: { id: string; latest: number }) {
  const { me } = useActions()
  const versions = useVersions(id)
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
  // Every chat that worked on this, newest first.
  const chats = new Map<string, { name?: string; agent: string }>()
  for (const a of [...(it.progress ?? []).map((p) => p.author).reverse(), it.created_by])
    if (a.session_id && !chats.has(a.session_id)) chats.set(a.session_id, { name: a.session_name, agent: a.name })

  return (
    <dl className="details">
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
      <dt>Created</dt>
      <dd title={fullTime(it.created_at)}>
        {ago(it.created_at)} {by(it.created_by, me)}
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
