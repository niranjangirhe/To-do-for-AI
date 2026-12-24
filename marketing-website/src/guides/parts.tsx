import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Box } from '../HeroPicture'

/** The pieces a guide is written with. */

export type Section = { id: string; title: string; body: ReactNode }

const SHOT_BASE = `${import.meta.env.BASE_URL}screenshots/`

/** Something said in a chat: by you, or by your agent. */
export function Say({ who, children }: { who: 'you' | 'agent'; children: ReactNode }) {
  return (
    <div className={`say say-${who}`}>
      <p className="pen">{who === 'you' ? 'you say' : 'your agent says'}</p>
      <p className={`bubble ${who === 'you' ? 'bubble-you' : ''}`}>{children}</p>
    </div>
  )
}

/** A back-and-forth, in the order it happens. */
export function Chat({ children }: { children: ReactNode }) {
  return <div className="guide-chat">{children}</div>
}

/** Words to give to an agent, with a button that copies them. */
export function Prompt({ children, label = 'say this to your agent' }: { children: string; label?: string }) {
  const [copied, setCopied] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(children)
      setCopied(true)
      clearTimeout(timer.current)
      timer.current = setTimeout(() => setCopied(false), 1800)
    } catch {
      // The browser refused. The text is on the page, so it can be selected by hand.
    }
  }

  return (
    <figure className="prompt">
      <figcaption className="pen">{label}</figcaption>
      <div>
        <p>{children}</p>
        <button type="button" onClick={copy} aria-live="polite">
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
    </figure>
  )
}

/** A short aside in the pen voice. */
export function Tip({ title = 'tip', children }: { title?: string; children: ReactNode }) {
  return (
    <aside className="tip">
      <p className="pen">{title}</p>
      <div>{children}</div>
    </aside>
  )
}

export function Steps({ children }: { children: ReactNode }) {
  return <ol className="steps">{children}</ol>
}

export function Step({ title, children }: { title: string; children: ReactNode }) {
  return (
    <li>
      <h3>{title}</h3>
      {children}
    </li>
  )
}

/** A screenshot of the app. `file` is a name in public/screenshots. */
export function Shot(props: {
  file: string
  width: number
  height: number
  alt: string
  caption?: string
  size?: 'wide' | 'small'
  /** For pictures that carry their own shadow on a clear background. */
  bare?: boolean
}) {
  return (
    <figure className={`shot shot-${props.size ?? 'wide'} ${props.bare ? 'shot-bare' : ''}`}>
      <img
        src={`${SHOT_BASE}${props.file}`}
        width={props.width}
        height={props.height}
        loading="lazy"
        alt={props.alt}
      />
      {props.caption && <figcaption className="pen">{props.caption}</figcaption>}
    </figure>
  )
}

/** A plain list where each line starts with a tick. */
export function Checks({ children }: { children: ReactNode }) {
  return <ul className="checks">{children}</ul>
}

export function Check({ children }: { children: ReactNode }) {
  return (
    <li>
      <Box done />
      <span>{children}</span>
    </li>
  )
}

/** What an agent writes into a to-do, as it looks in the app. */
export function ContextCard({ title, rows }: { title: string; rows: [string, ReactNode][] }) {
  return (
    <div className="context-card">
      <p className="list-row">
        <Box />
        <span>{title}</span>
      </p>
      <dl>
        {rows.map(([label, text]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{text}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}

/** Keyboard shortcuts, one row per action. */
export function Shortcuts({ rows }: { rows: [string, string, string][] }) {
  return (
    <div className="table-scroll">
      <table className="shortcuts">
        <thead>
          <tr>
            <th scope="col">To</th>
            <th scope="col">Mac</th>
            <th scope="col">Windows</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([action, mac, windows]) => (
            <tr key={action}>
              <th scope="row">{action}</th>
              <td>
                <kbd>{mac}</kbd>
              </td>
              <td>
                <kbd>{windows}</kbd>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
