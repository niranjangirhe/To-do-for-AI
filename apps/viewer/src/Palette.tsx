import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { getItem, isDown, listItems, type Item, type ItemSummary } from './api'
import { useActions, type Target } from './actions'
import { Dialog } from './bits'
import { focusWhenOpen } from './focus'
import { Icon, type IconName } from './icons'
import { itemKey } from './ItemView'
import { useProjects } from './List'
import { isMac } from './keys'
import { cached } from './live'
import { setTheme, themes } from './theme'
import { fromList, itemUrl, listUrl, mainViews, NO_PROJECT, usePlace, views } from './urls'
import { groupOf, isClosed, statusLabel } from './words'

interface Entry {
  key: string
  icon: IconName
  label: string
  hint?: string
  run: (e: { newTab: boolean }) => void
  item?: Target
}

const MAX_RESULTS = 8

/** "td_8f2k3x", also inside a pasted start prompt or link. */
const idIn = (q: string) => /\btd_[a-z0-9]+\b/i.exec(q)?.[0].toLowerCase()

async function find(q: string): Promise<ItemSummary[]> {
  const id = idIn(q)
  if (id) {
    const it = await getItem(id).catch((e) => {
      if (isDown(e)) throw e
      return undefined
    })
    if (it) return [{ ...it, project: it.project?.name }]
  }
  const { items } = await listItems({ q, include_done: true, limit: 40 })
  // Matches in the title first, then what's still to do.
  const words = q.toLowerCase().split(/\s+/)
  const score = (r: ItemSummary) => {
    const title = r.title.toLowerCase()
    return (
      (title.startsWith(words[0]) ? 1 : 0) +
      (words.every((w) => title.includes(w)) ? 2 : 0) +
      (isClosed(r.status) ? 0 : 2)
    )
  }
  return items.sort((a, b) => score(b) - score(a)).slice(0, MAX_RESULTS)
}

export function Palette() {
  const { show, tick, copyPrompt, statusOf } = useActions()
  const { place, navigate } = usePlace()
  const projects = useProjects()
  const [text, setText] = useState('')
  const [found, setFound] = useState<{ q: string; items: ItemSummary[]; failed?: boolean }>()
  const [at, setAt] = useState(0)
  const [target, setTarget] = useState<string>()
  const listId = useId()
  const box = useRef<HTMLDivElement>(null)
  const q = text.trim()

  useEffect(() => {
    if (!q) return
    let stale = false
    const t = window.setTimeout(() => {
      find(q).then(
        (items) => !stale && setFound({ q, items }),
        () => !stale && setFound({ q, items: [], failed: true }),
      )
    }, 120)
    return () => {
      stale = true
      window.clearTimeout(t)
    }
  }, [q])

  const open = place.item ? cached<Item>(itemKey(place.item)) : undefined
  const results = useMemo(
    () =>
      (q && found ? found.items : []).flatMap((r) => {
        const status = statusOf(r)
        return status === 'deleted' ? [] : [{ ...r, status }]
      }),
    [q, found, statusOf],
  )

  // Commands act on the to-do that was highlighted last, or the open one.
  const openStatus = open && statusOf(open)
  const subject: Target | undefined = q
    ? (results.find((r) => r.id === target) ?? results[0])
    : open && openStatus && openStatus !== 'deleted'
      ? { id: open.id, title: open.title, status: openStatus }
      : undefined

  const go = (href: string) => () => navigate(href)
  const commands: Entry[] = []
  const add = (label: string, icon: IconName, run: () => void, hint?: string) =>
    commands.push({ key: label, icon, label, hint, run })

  for (const v of mainViews) add(`Go to ${views[v].label}`, views[v].group ?? 'list', go(listUrl({ ...place, view: v })))
  add('Go to All to-dos', 'list', go(listUrl({ ...place, view: 'all' })))
  add('Go to Activity', 'activity', go(listUrl({ ...place, view: 'activity' })))
  if (place.kind === 'handoff') add('Show to-dos and handoffs', 'handoff', go(listUrl({ ...place, kind: undefined })))
  else add('Show only handoffs', 'handoff', go(listUrl({ ...place, kind: 'handoff' })))
  if (place.project) add('Show all projects', 'folder', go(listUrl({ ...place, project: undefined })))
  for (const p of projects ?? [])
    if (p.id !== place.project)
      commands.push({
        key: p.id,
        icon: 'folder',
        label: `Show project ${p.name}`,
        run: go(listUrl({ ...place, project: p.id })),
      })
  if (projects?.length) add('Show no project', 'folder', go(listUrl({ ...place, project: NO_PROJECT })))
  for (const t of themes) add(`Theme: ${t.label.toLowerCase()}`, 'sun', () => setTheme(t.key))
  add('Keyboard shortcuts', 'keyboard', () => show({ kind: 'keys' }))

  const words = q.toLowerCase().split(/\s+/)
  const matching = q
    ? commands
        .filter((c) => words.every((w) => c.label.toLowerCase().split(/[\s:]+/).some((l) => l.startsWith(w))))
        .slice(0, 5)
    : commands

  const first: Entry[] = results.map((r) => ({
    key: r.id,
    icon: groupOf(r.status),
    label: r.title,
    hint: statusLabel(r.status),
    item: r,
    run: ({ newTab }) => {
      const href = itemUrl(r.id, { ...place, q: undefined })
      if (newTab) window.open(href, '_blank', 'noopener')
      else {
        focusWhenOpen()
        navigate(href, { state: place.item ? undefined : fromList })
      }
    },
  }))
  const second: Entry[] = []
  if (subject) {
    const s = subject
    second.push(
      { key: 'copy', icon: 'copy', label: `Copy prompt for “${s.title}”`, hint: 'C', run: () => copyPrompt(s.id) },
      {
        key: 'done',
        icon: 'check',
        label: isClosed(s.status) ? 'Mark it not done' : 'Mark it done',
        hint: 'E',
        run: () => tick(s),
      },
    )
    if (!q)
      second.push(
        { key: 'edit', icon: 'edit', label: 'Edit it', run: () => show({ kind: 'edit', id: s.id }) },
        { key: 'delete', icon: 'trash', label: 'Delete it', run: () => show({ kind: 'delete', item: s }) },
      )
  }
  second.push({
    key: 'new',
    icon: 'plus',
    label: q ? `New to-do “${q}”` : 'New to-do',
    hint: 'N',
    run: () => show({ kind: 'new', title: q || undefined }),
  })
  if (q && results.length)
    second.push({
      key: 'filter',
      icon: 'search',
      label: `Show every match for “${q}” in the list`,
      run: go(listUrl({ ...place, view: 'all', q })),
    })
  // A command typed by name comes before to-dos that happen to mention it.
  const groups = (q ? [first, second, matching] : [second, matching]).filter((g) => g.length)
  const all = groups.flat()
  const index = Math.min(at, all.length - 1)
  const current = all[index]

  const move = (i: number) => {
    const n = (i + all.length) % all.length
    setAt(n)
    if (all[n]?.item) setTarget(all[n].item.id)
  }
  useEffect(() => {
    box.current?.querySelector('[aria-selected=true]')?.scrollIntoView({ block: 'nearest' })
  }, [index])

  const run = (e: Entry, newTab = false) => {
    show(undefined) // first, so a command may open something else
    e.run({ newTab })
  }

  const searching = !!q && found?.q !== q
  const optionId = (e: Entry) => listId + e.key.replace(/\W/g, '_')
  return (
    <Dialog label="Search or run a command" className="palette" onClose={() => show(undefined)}>
      <div className="palette-field">
        <Icon name="search" size={19} />
        <input
          type="text"
          autoFocus
          role="combobox"
          aria-label="Search or run a command"
          aria-expanded="true"
          aria-controls={listId}
          aria-activedescendant={current && optionId(current)}
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
          enterKeyHint="go"
          placeholder="Search or run a command"
          value={text}
          onChange={(e) => {
            setText(e.target.value)
            setAt(0)
            setTarget(undefined)
          }}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || e.keyCode === 229) return
            if (e.key === 'ArrowDown') move(index + 1)
            else if (e.key === 'ArrowUp') move(index - 1)
            else if (e.key === 'Enter' && current) {
              // Return came before the results did: wait for them.
              if (searching && !current.item) return e.preventDefault()
              run(current, e.metaKey || e.ctrlKey)
            } else return
            e.preventDefault()
          }}
        />
        <button type="button" className="link phone-only" onClick={() => show(undefined)}>
          Cancel
        </button>
      </div>
      <div className="palette-list" role="listbox" id={listId} aria-label="Results" ref={box}>
        {q && found?.q === q && !results.length && (
          <p className="palette-none" role="status">
            {found.failed ? 'Can’t search right now.' : 'No to-dos match.'}
          </p>
        )}
        {groups.map((g, gi) => (
          <div key={gi} className="palette-group" role="presentation">
            {g.map((e) => {
              const i = all.indexOf(e)
              const on = i === index
              return (
                <div
                  key={e.key}
                  id={optionId(e)}
                  role="option"
                  aria-selected={on}
                  onPointerMove={() => on || move(i)}
                  onMouseDown={(ev) => ev.preventDefault()} // the field keeps the focus
                  onClick={(ev) => run(e, ev.metaKey || ev.ctrlKey)}
                >
                  <Icon name={e.icon} size={18} />
                  <span className="clip grow">{e.label}</span>
                  <span className="hint">{on && e.item ? `${isMac ? 'Return' : 'Enter'} to open` : e.hint}</span>
                </div>
              )
            })}
          </div>
        ))}
      </div>
    </Dialog>
  )
}

