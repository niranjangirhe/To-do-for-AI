import { useLayoutEffect, useRef, useState, type CSSProperties } from 'react'

type Side = 'left' | 'right'
type Target = 'status' | 'title' | 'summary' | 'context' | 'progress' | 'author'

const CALLOUTS: { target: Target; side: Side; text: string }[] = [
  { target: 'title', side: 'left', text: 'a title and a note, for you' },
  { target: 'summary', side: 'left', text: 'agents read this first' },
  { target: 'author', side: 'left', text: 'who did what: you, or which agent' },
  { target: 'status', side: 'right', text: 'open → in progress → done' },
  { target: 'context', side: 'right', text: 'everything the next agent needs' },
  { target: 'progress', side: 'right', text: 'each step, added as it happens' },
]

type Placed = { target: Target; side: Side; text: string; y: number; x: number }

/**
 * A to-do card with hand-drawn style callouts pointing at its parts
 * (desktop), or a plain list of the parts (mobile).
 */
export function Anatomy() {
  const wrap = useRef<HTMLDivElement>(null)
  const refs = useRef<Partial<Record<Target, HTMLElement | null>>>({})
  const [placed, setPlaced] = useState<Placed[]>([])
  const [size, setSize] = useState({ w: 0, h: 0, gap: 168 })

  useLayoutEffect(() => {
    const el = wrap.current
    if (!el) return
    const measure = () => {
      const box = el.getBoundingClientRect()
      // keep in sync with .callout widths in index.css
      const gap = (window.innerWidth >= 1100 ? 260 : 200) + 8
      setSize({ w: box.width, h: box.height, gap })
      setPlaced(
        CALLOUTS.flatMap((c) => {
          const t = refs.current[c.target]
          if (!t) return []
          const r = t.getBoundingClientRect()
          return [
            {
              ...c,
              y: r.top - box.top + Math.min(r.height / 2, 14),
              x: c.side === 'left' ? r.left - box.left - 6 : r.right - box.left + 6,
            },
          ]
        }),
      )
    }
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const set = (k: Target) => (node: HTMLElement | null) => {
    refs.current[k] = node
  }

  return (
    <>
      <div className="anatomy" ref={wrap}>
        <svg className="anatomy-lines" width={size.w} height={size.h} aria-hidden="true">
          {placed.map((p, i) => {
            const from = p.side === 'left' ? size.gap : size.w - size.gap
            const mid = (from + p.x) / 2
            return (
              <path
                key={p.target}
                style={{ '--n': i } as CSSProperties}
                d={`M ${from} ${p.y} C ${mid} ${p.y - 10}, ${mid} ${p.y + 10}, ${p.x} ${p.y}`}
              />
            )
          })}
        </svg>

        {placed.map((p, i) => (
          <p
            key={p.target}
            className={`callout callout-${p.side}`}
            style={{ top: p.y, '--n': i } as CSSProperties}
            aria-hidden="true"
          >
            {p.text}
          </p>
        ))}

        <article className="todo-card" aria-label="An example to-do">
          <div className="todo-head">
            <span className="todo-check" aria-hidden="true" />
            <span className="todo-id">td_8f2k</span>
            <span className="todo-status" ref={set('status')}>
              open
            </span>
          </div>
          <div ref={set('title')}>
            <h3 className="todo-title">add dark mode to the app</h3>
            <p className="todo-notes">do it next month, after the launch</p>
          </div>

          <div className="todo-part" ref={set('summary')}>
            <p className="todo-label">summary</p>
            <p>A dark theme for every page, with a switch in Settings.</p>
          </div>

          <div className="todo-part" ref={set('context')}>
            <p className="todo-label">context</p>
            <p>
              <b>goal</b> easy to read at night
              <br />
              <b>decided</b> dark grey, not pure black
              <br />
              <b>ruled out</b> a different colour per page
              <br />
              <b>files</b> <code>src/theme.css</code>
            </p>
          </div>

          <div className="todo-part" ref={set('progress')}>
            <p className="todo-label">progress</p>
            <p>
              <span className="who" ref={set('author')}>
                claude
              </span>{' '}
              saved it from the chat
              <br />
              <span className="who">you</span> moved it to next month
            </p>
          </div>
        </article>
      </div>

      <dl className="parts">
        <dt>title &amp; notes</dt>
        <dd>for you. short, readable at a glance.</dd>
        <dt>summary</dt>
        <dd>for agents. a few sentences, so they can find the right to-do without reading them all.</dd>
        <dt>context</dt>
        <dd>for agents. goals, decisions, rejected ideas, files, what "done" means. every version is kept.</dd>
        <dt>progress</dt>
        <dd>for both. agents add steps as they work. nothing gets overwritten.</dd>
        <dt>author</dt>
        <dd>every change says who made it: you, or which agent.</dd>
      </dl>
    </>
  )
}
