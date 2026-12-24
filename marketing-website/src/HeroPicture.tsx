import { useEffect, useRef, useState } from 'react'

/**
 * The stages of the story, and how long each lasts: before the first chat, first
 * chat, list, second chat, finished with the to-do ticked, fading out.
 */
const STAGE_MS = [700, 3300, 3300, 3700, 4000, 500]
const FINISHED = 4
const LEAVING = 5

const reducedMotion = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches

/**
 * The whole product in one picture: a chat with one agent, the to-do it saves,
 * and another agent carrying on from it later. It loops. Each part waits until
 * it is on screen, and it only starts over while the first chat is on screen,
 * because on phones the parts are stacked and may not all fit.
 */
export function HeroPicture() {
  const [stage, setStage] = useState(() => (reducedMotion() ? FINISHED : 0))
  const parts = useRef<(HTMLDivElement | null)[]>([])

  useEffect(() => {
    if (reducedMotion()) return
    const mustBeVisible = stage === FINISHED ? parts.current[0] : parts.current[stage]
    let waited = false
    let visible = !mustBeVisible
    const next = () => {
      if (waited && visible) setStage((stage + 1) % STAGE_MS.length)
    }
    const timer = setTimeout(() => {
      waited = true
      next()
    }, STAGE_MS[stage])
    const observer = new IntersectionObserver(
      ([entry]) => {
        visible = entry.isIntersecting
        next()
      },
      { threshold: 0.6 },
    )
    if (mustBeVisible) observer.observe(mustBeVisible)
    return () => {
      clearTimeout(timer)
      observer.disconnect()
    }
  }, [stage])

  const part = (index: number) => ({
    ref: (node: HTMLDivElement | null) => {
      parts.current[index] = node
    },
    className: `story-step ${stage > index ? 'play' : 'wait'}`,
  })
  const finished = stage >= FINISHED

  return (
    <div className={`story ${stage === LEAVING ? 'leaving' : ''}`}>
      <div {...part(0)}>
        <p className="pen">today, in one agent</p>
        <div className="chat">
          <p className="chat-name">Claude Code</p>
          <p className="bubble bubble-you">Let's add dark mode next month. Save our plan.</p>
          <Reply>Saved to your list.</Reply>
        </div>
      </div>

      <Arrow play={stage > 0} />

      <div {...part(1)}>
        <p className="pen">your list keeps the whole plan</p>
        <div className="list">
          <p className="list-row">
            <Box done />
            <span>Fix the login button</span>
          </p>
          <div className="list-open">
            <p className="list-row">
              <Box done className={finished ? 'tick' : 'unticked'} />
              <span>Add dark mode</span>
            </p>
            <ul>
              <li>dark grey, not black</li>
              <li>a switch in Settings</li>
              <li>start with the home page</li>
            </ul>
          </div>
          <p className="list-row">
            <Box />
            <span>Book the dentist</span>
          </p>
        </div>
      </div>

      <Arrow play={stage > 1} />

      <div {...part(2)}>
        <p className="pen">next month, in any agent</p>
        <div className="chat">
          <p className="chat-name">Codex</p>
          <p className="bubble bubble-you">Start the dark mode to-do.</p>
          <Reply>Dark grey, with a switch in Settings. Starting with the home page.</Reply>
        </div>
      </div>
    </div>
  )
}

function Reply({ children }: { children: string }) {
  return (
    <div className="reply">
      <span className="typing" aria-hidden="true">
        <i />
        <i />
        <i />
      </span>
      <p className="bubble">{children}</p>
    </div>
  )
}

/** The to-do travels along the arrow, so the two chats read as connected. */
function Arrow({ play }: { play: boolean }) {
  return (
    <svg className={`arrow ${play ? 'play' : 'wait'}`} viewBox="0 0 90 40" aria-hidden="true">
      <path className="arrow-line" d="M4 26 C 26 6, 52 8, 80 22" />
      <path className="arrow-head" d="M69 24 L 82 23 L 77 11" />
      <rect className="arrow-todo" x="-8" y="-8" width="16" height="16" rx="4" />
    </svg>
  )
}

export function Box({ done = false, className = '' }: { done?: boolean; className?: string }) {
  return (
    <svg className={`box ${className}`} viewBox="0 0 20 20" aria-hidden="true">
      <rect x="1.5" y="1.5" width="17" height="17" rx="4.5" />
      {done && <path d="M5.5 10.5l3 3 6-7" pathLength={1} />}
    </svg>
  )
}
