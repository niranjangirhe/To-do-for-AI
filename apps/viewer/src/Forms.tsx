import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import {
  ApiError,
  createItem,
  errorText,
  getItem,
  patchItem,
  replaceContext,
  type Item,
  type ItemPatch,
  type Priority,
} from './api'
import { useActions, type Target } from './actions'
import { Dialog } from './bits'
import { readDraft, saveDraft } from './drafts'
import { chars } from './format'
import { useProjects } from './List'
import { cached, useLive } from './live'
import { itemUrl, NO_PROJECT, usePlace } from './urls'
import { useWide } from './wide'
import { groupOf, isMe } from './words'
import { itemKey } from './ItemView'

type Errors = Record<string, string | undefined>

/** Puts a refused save next to the field it's about. */
function errorsFrom(e: unknown, fields: string[]): Errors {
  if (e instanceof ApiError && e.field && fields.includes(e.field)) return { [e.field]: errorText(e) }
  return { form: errorText(e) }
}

// ---------- parts ----------

function Field({
  label,
  hint,
  error,
  value,
  max,
  children,
}: {
  label: string
  hint?: string
  error?: string
  value?: string
  max?: number
  children: (props: { id: string; 'aria-describedby'?: string; 'aria-invalid'?: boolean }) => ReactNode
}) {
  const id = useId()
  const n = value === undefined ? 0 : chars(value)
  const near = max !== undefined && n > max * 0.8
  const note = error || hint || near
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {children({ id, 'aria-describedby': note ? id + 'n' : undefined, 'aria-invalid': error ? true : undefined })}
      {note && (
        <div id={id + 'n'} className="field-note">
          {error ? (
            <span className="error" role="alert">
              {error}
            </span>
          ) : (
            <span>{hint}</span>
          )}
          {near && (
            <span className={n > max ? 'error' : ''}>
              {n} of {max}
            </span>
          )}
        </div>
      )}
    </div>
  )
}

function Pick<T extends string>({
  label,
  value,
  options,
  onPick,
}: {
  label: string
  value: T
  options: [T, string][]
  onPick: (v: T) => void
}) {
  const name = useId()
  return (
    <fieldset className="pick">
      <legend>{label}</legend>
      <div>
        {options.map(([v, text]) => (
          <label key={v}>
            <input type="radio" name={name} checked={v === value} onChange={() => onPick(v)} />
            <span>{text}</span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

type Who = 'me' | 'agent' | 'other'

function WhoField({
  who,
  name,
  error,
  onWho,
  onName,
}: {
  who: Who
  name: string
  error?: string
  onWho: (w: Who) => void
  onName: (n: string) => void
}) {
  const field = useRef<HTMLInputElement>(null)
  return (
    <>
      <Pick<Who>
        label="Who is it for?"
        value={who}
        options={[
          ['me', 'Me'],
          ['agent', 'An agent'],
          ['other', 'Someone else'],
        ]}
        onPick={(w) => {
          onWho(w)
          if (w === 'other') window.setTimeout(() => field.current?.focus())
        }}
      />
      {who === 'other' && (
        <Field label="Their name" value={name} max={40} error={error}>
          {(p) => <input ref={field} type="text" value={name} onChange={(e) => onName(e.target.value)} {...p} />}
        </Field>
      )}
    </>
  )
}

const forValue = (who: Who, name: string, me: string) => (who === 'me' ? me : who === 'agent' ? '' : name.trim())

const priorityOptions: [Priority, string][] = [
  ['high', 'High'],
  ['normal', 'Normal'],
  ['low', 'Low'],
]

function ProjectField({ value, onPick, error }: { value: string; onPick: (id: string) => void; error?: string }) {
  const projects = useProjects() ?? []
  return (
    <Field label="Project" error={error}>
      {(p) => (
        <select value={value} onChange={(e) => onPick(e.target.value)} {...p}>
          <option value="">No project</option>
          {projects.map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
      )}
    </Field>
  )
}

/** ⌘Return or Ctrl Return saves from any field. */
const saveKey = (save: () => void) => (e: React.KeyboardEvent) => {
  if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.nativeEvent.isComposing) return
  e.preventDefault()
  save()
}

// ---------- new ----------

export function NewItem({ title: given, projectId }: { title?: string; projectId?: string }) {
  const { me, show, say, copyPrompt } = useActions()
  const { refresh } = useLive()
  const { place, navigate } = usePlace()
  const wide = useWide()
  const [title, setTitle] = useState(() => given ?? readDraft('new'))
  const [who, setWho] = useState<Who>('agent')
  const [name, setName] = useState('')
  const [summary, setSummary] = useState(() => readDraft('new.summary'))
  const [priority, setPriority] = useState<Priority>('normal')
  const [project, setProject] = useState(
    () => projectId ?? (place.project && place.project !== NO_PROJECT ? place.project : ''),
  )
  const [more, setMore] = useState(() => !!readDraft('new.summary'))
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  const field = useRef<HTMLInputElement>(null)

  // Closing by accident keeps what was typed for next time.
  useEffect(() => saveDraft('new', title), [title])
  useEffect(() => saveDraft('new.summary', summary), [summary])
  const forget = () => {
    saveDraft('new', '')
    saveDraft('new.summary', '')
  }

  const save = async () => {
    if (busy) return
    if (!title.trim()) {
      setErrors({ title: 'Say what needs doing.' })
      return field.current?.focus()
    }
    if (who === 'other' && !name.trim()) return setErrors({ for: 'Write their name, or pick someone else above.' })
    setBusy(true)
    try {
      const it = await createItem({
        title: title.trim(),
        for: forValue(who, name, me) || undefined,
        summary: summary.trim() || undefined,
        priority,
        project_id: project || undefined,
      })
      forget()
      show(undefined)
      refresh()
      say('Added', who === 'agent' ? { label: 'Copy prompt', run: () => copyPrompt(it.id) } : undefined)
      // Go where it can be seen.
      const inView = place.view === 'overview' || place.view === 'ready' || place.view === 'all'
      const fits = (!place.project || place.project === (project || NO_PROJECT)) && !place.kind && !place.q
      const f = inView && fits && !place.session ? place : { view: 'overview' as const }
      if (wide) navigate(itemUrl(it.id, f))
      else if (f !== place || place.item) navigate('/')
    } catch (e) {
      setErrors(errorsFrom(e, ['title', 'summary', 'for', 'project_id']))
      setBusy(false)
    }
  }

  return (
    <Dialog label="New to-do" onClose={() => !busy && show(undefined)}>
      <form
        className="form"
        onKeyDown={saveKey(() => void save())}
        onSubmit={(e) => {
          e.preventDefault()
          void save()
        }}
      >
        <div className="form-body">
          <label className="new-title">
            New to-do
            <input
              ref={field}
              type="text"
              autoFocus
              placeholder="What needs doing?"
              value={title}
              aria-invalid={errors.title ? true : undefined}
              aria-describedby="new-title-note"
              onChange={(e) => setTitle(e.target.value)}
            />
          </label>
          <div id="new-title-note" className={errors.title || chars(title) > 160 ? 'field-note' : 'offscreen'}>
            <span className="error" role="alert">
              {errors.title}
            </span>
            {chars(title) > 160 && <span className={chars(title) > 200 ? 'error' : ''}>{chars(title)} of 200</span>}
          </div>
          <WhoField who={who} name={name} error={errors.for} onWho={setWho} onName={setName} />
          {more ? (
            <>
              <Field label="Summary" hint="What it’s about, in a sentence or two." value={summary} max={400} error={errors.summary}>
                {(p) => <textarea rows={3} value={summary} onChange={(e) => setSummary(e.target.value)} {...p} />}
              </Field>
              <Pick label="Priority" value={priority} options={priorityOptions} onPick={setPriority} />
              <ProjectField value={project} onPick={setProject} error={errors.project_id} />
            </>
          ) : (
            <button type="button" className="link start" onClick={() => setMore(true)}>
              Add details
            </button>
          )}
          {errors.form && (
            <p className="error" role="alert">
              {errors.form}
            </p>
          )}
        </div>
        <div className="form-buttons">
          <button
            type="button"
            className="button"
            onClick={() => {
              forget()
              show(undefined)
            }}
          >
            Cancel
          </button>
          <button type="submit" className="button primary" aria-disabled={busy}>
            {busy ? 'Adding' : 'Add'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}

// ---------- edit ----------

export function EditItem({ id }: { id: string }) {
  const { show } = useActions()
  const [it, setIt] = useState(() => cached<Item>(itemKey(id)))
  const [error, setError] = useState<string>()
  useEffect(() => {
    if (it) return
    getItem(id).then(setIt, (e) => setError(errorText(e)))
  }, [id, it])
  if (it) return <EditForm start={it} />
  return (
    <Dialog label="Edit" onClose={() => show(undefined)}>
      <div className="form">
        <p className="form-body">{error ?? 'Loading'}</p>
      </div>
    </Dialog>
  )
}

const tagList = (s: string) =>
  s
    .split(',')
    .map((t) => t.trim())
    .filter(Boolean)

function EditForm({ start }: { start: Item }) {
  const { me, show, say, statusOf } = useActions()
  const { refresh } = useLive()
  const id = start.id
  // What the server has, as far as we know. Only differences are sent.
  const [base, setBase] = useState(start)
  const [title, setTitle] = useState(start.title)
  const [summary, setSummary] = useState(start.summary ?? '')
  const [priority, setPriority] = useState(start.priority)
  const [who, setWho] = useState<Who>(!start.for ? 'agent' : isMe(start.for, me) ? 'me' : 'other')
  const [name, setName] = useState(start.for && !isMe(start.for, me) ? start.for : '')
  const [project, setProject] = useState(start.project?.id ?? '')
  const [tags, setTags] = useState((start.tags ?? []).join(', '))
  const [notes, setNotes] = useState(start.notes ?? '')
  const [context, setContext] = useState(start.context ?? '')
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  const [leaving, setLeaving] = useState(false)

  const patch: ItemPatch = {}
  if (title.trim() !== base.title) patch.title = title.trim()
  if (summary.trim() !== (base.summary ?? '')) patch.summary = summary.trim()
  if (priority !== base.priority) patch.priority = priority
  const forWhom = forValue(who, name, me)
  if (who === 'me' ? !isMe(base.for ?? '', me) : forWhom !== (base.for ?? '')) patch.for = forWhom
  if (project !== (base.project?.id ?? '')) patch.project_id = project
  if (tagList(tags).join() !== (base.tags ?? []).join()) patch.tags = tagList(tags)
  if (notes !== (base.notes ?? '')) patch.notes = notes
  const newContext = context !== (base.context ?? '')
  const changed = newContext || Object.keys(patch).length > 0

  useEffect(() => {
    if (!changed) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [changed])

  const close = () => {
    if (busy) return
    if (changed) setLeaving(true)
    else show(undefined)
  }

  const save = async () => {
    if (busy) return
    if (!title.trim()) return setErrors({ title: 'A to-do needs a title.' })
    if (who === 'other' && !name.trim()) return setErrors({ for: 'Write their name, or pick someone else above.' })
    setBusy(true)
    setErrors({})
    let had = base
    try {
      if (newContext) {
        // An agent may have written new notes since this form opened.
        const now = await getItem(id)
        if (now.context_version !== base.context_version && now.context !== context) {
          setBase({ ...base, context: now.context, context_version: now.context_version })
          setErrors({
            context:
              'These notes were changed while you were editing. Save again to replace them; the other version stays in the history.',
          })
          setBusy(false)
          return
        }
      }
      if (Object.keys(patch).length) {
        const saved = await patchItem(id, patch)
        had = { ...saved, context: base.context, context_version: base.context_version }
        setTags((saved.tags ?? []).join(', '))
      }
      if (newContext) await replaceContext(id, context)
      show(undefined)
      refresh()
      if (changed) say('Saved')
    } catch (e) {
      setBase(had) // keep what did get saved from being sent again
      refresh()
      setErrors(errorsFrom(e, ['title', 'summary', 'for', 'project_id', 'tags', 'notes', 'context']))
      setBusy(false)
    }
  }

  const status = statusOf(base)
  const running = status !== 'deleted' && groupOf(status) === 'running'

  return (
    <Dialog label="Edit to-do" className="wide-dialog" onClose={close}>
      <form
        className="form"
        onKeyDown={saveKey(() => void save())}
        onSubmit={(e) => {
          e.preventDefault()
          void save()
        }}
      >
        <div className="form-body">
          <h2 tabIndex={-1} data-first>
            Edit
          </h2>
          {running && (
            <p className="muted">An agent is working on this. It sees your changes the next time it reads the to-do.</p>
          )}
          <Field label="Title" value={title} max={200} error={errors.title}>
            {(p) => <input type="text" value={title} onChange={(e) => setTitle(e.target.value)} {...p} />}
          </Field>
          <Field label="Summary" value={summary} max={400} error={errors.summary}>
            {(p) => <textarea rows={3} value={summary} onChange={(e) => setSummary(e.target.value)} {...p} />}
          </Field>
          <WhoField who={who} name={name} error={errors.for} onWho={setWho} onName={setName} />
          <Pick label="Priority" value={priority} options={priorityOptions} onPick={setPriority} />
          <ProjectField value={project} onPick={setProject} error={errors.project_id} />
          <Field label="Tags" hint="Separate them with commas." error={errors.tags}>
            {(p) => <input type="text" value={tags} onChange={(e) => setTags(e.target.value)} {...p} />}
          </Field>
          <Field label="Notes" value={notes} max={4000} error={errors.notes}>
            {(p) => <textarea rows={4} value={notes} onChange={(e) => setNotes(e.target.value)} {...p} />}
          </Field>
          <Field
            label="Notes for the agent"
            hint="Everything an agent needs to do this. Markdown works. Older versions are kept."
            value={context}
            max={65536}
            error={errors.context}
          >
            {(p) => (
              <textarea
                className="code"
                rows={9}
                spellCheck={false}
                value={context}
                onChange={(e) => setContext(e.target.value)}
                {...p}
              />
            )}
          </Field>
        </div>
        {errors.form && (
          <p className="error form-error" role="alert">
            {errors.form}
          </p>
        )}
        {leaving ? (
          <div key="leave" className="form-buttons" role="alert">
            <span className="grow">Leave without saving?</span>
            <button type="button" className="button" autoFocus onClick={() => setLeaving(false)}>
              Keep editing
            </button>
            <button type="button" className="button danger" onClick={() => show(undefined)}>
              Discard
            </button>
          </div>
        ) : (
          <div key="save" className="form-buttons">
            <button
              type="button"
              className="link danger grow"
              onClick={() => show({ kind: 'delete', item: { id, title: base.title, status: base.status } })}
            >
              Delete
            </button>
            <button type="button" className="button" onClick={close}>
              Cancel
            </button>
            <button type="submit" className="button primary" aria-disabled={busy}>
              {busy ? 'Saving' : 'Save'}
            </button>
          </div>
        )}
      </form>
    </Dialog>
  )
}

// ---------- small ones ----------

export function DeleteItem({ item }: { item: Target }) {
  const { show, remove } = useActions()
  const { place, navigate, list } = usePlace()
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  return (
    <Dialog label="Delete this to-do?" onClose={() => !busy && show(undefined)}>
      <div className="form">
        <div className="form-body">
          <h2>Delete this to-do?</h2>
          <p>
            “{item.title}” and its history will be gone for everyone, agents too. This can’t be undone.
          </p>
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
        </div>
        <div className="form-buttons">
          <button type="button" className="button" data-first onClick={() => show(undefined)}>
            Keep it
          </button>
          <button
            type="button"
            className="button danger"
            aria-disabled={busy}
            onClick={async () => {
              if (busy) return
              setBusy(true)
              try {
                await remove(item.id)
                show(undefined)
                if (place.item === item.id) navigate(list, { replace: true })
              } catch (e) {
                setError(errorText(e))
                setBusy(false)
              }
            }}
          >
            Delete
          </button>
        </div>
      </div>
    </Dialog>
  )
}

/** The browser refused to copy: show the text, selected, to copy by hand. */
export function CopyByHand({ text }: { text: string }) {
  const { show } = useActions()
  const mac = /Mac|iPhone|iPad/.test(navigator.userAgent)
  return (
    <Dialog label="Copy this" onClose={() => show(undefined)}>
      <div className="form">
        <div className="form-body">
          <label className="new-title">
            Copy this
            <input
              type="text"
              readOnly
              value={text}
              ref={(el) => {
                el?.focus()
                el?.select()
              }}
              onFocus={(e) => e.currentTarget.select()}
            />
          </label>
          <p className="muted">
            Your browser doesn’t let this page copy for you. The text is selected: press {mac ? '⌘C' : 'Ctrl C'}.
          </p>
        </div>
        <div className="form-buttons">
          <button type="button" className="button primary" onClick={() => show(undefined)}>
            Done
          </button>
        </div>
      </div>
    </Dialog>
  )
}

