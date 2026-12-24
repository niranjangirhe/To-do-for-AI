import type { CSSProperties, ReactNode } from 'react'

/*
 * The site's drawings. One hand: ink outlines on paper, green for what the
 * app adds, dotted green arrows for something moving from one place to
 * another, and a pen note where a word helps. They are decoration beside text
 * that says the same thing, so they are hidden from screen readers.
 *
 * Paths with the class "draw" are drawn in when the drawing scrolls into view
 * (see .reveal in index.css). `i` sets the order.
 */

function Art({ children, className = '' }: { children: ReactNode; className?: string }) {
  return (
    <svg className={`art ${className}`} viewBox="0 0 360 220" aria-hidden="true">
      {children}
    </svg>
  )
}

const order = (i: number) => ({ '--i': i }) as CSSProperties

function Tick({ d, i = 0, width = 2.8 }: { d: string; i?: number; width?: number }) {
  return <path className="green draw" d={d} pathLength={1} strokeWidth={width} style={order(i)} />
}

function Dots({ d, head, i = 0 }: { d: string; head: string; i?: number }) {
  return (
    <g className="arrow-in" style={order(i)}>
      <path className="dots" d={d} />
      <path className="dots-head" d={head} />
    </g>
  )
}

function Sparkle({ x, y, s = 1 }: { x: number; y: number; s?: number }) {
  return (
    <path
      className="spark"
      transform={`translate(${x} ${y}) scale(${s})`}
      d="M0 -9 C 1 -3, 3 -1, 9 0 C 3 1, 1 3, 0 9 C -1 3, -3 1, -9 0 C -3 -1, -1 -3, 0 -9z"
    />
  )
}

/** Step 1: the app's setup, with a tick for each agent it connects. */
export function ArtSetup() {
  const rows = ['Claude Code', 'Codex', 'Antigravity']
  return (
    <Art>
      <rect className="paper" x="62" y="26" width="236" height="168" rx="16" />
      <circle className="faint-fill" cx="82" cy="46" r="4" />
      <circle className="faint-fill" cx="96" cy="46" r="4" />
      <circle className="faint-fill" cx="110" cy="46" r="4" />
      <path className="faint" d="M62 64h236" />
      {rows.map((name, i) => (
        <g key={name}>
          <circle className="soft" cx="96" cy={96 + i * 34} r="11" />
          <Tick d={`M90.5 ${96 + i * 34}l4 4 7-8.5`} i={i + 1} />
          <text className="label" x="120" y={101 + i * 34}>
            {name}
          </text>
          <text className="pen-s" x="286" y={101 + i * 34} textAnchor="end">
            connected
          </text>
        </g>
      ))}
    </Art>
  )
}

/** Step 2: a chat on the left, and the to-do it turns into on the right. */
export function ArtSave() {
  return (
    <Art>
      <rect className="soft" x="22" y="54" width="158" height="44" rx="14" />
      <text className="label" x="38" y="81">
        Save this for later.
      </text>
      <rect className="grey" x="22" y="110" width="96" height="40" rx="14" />
      <text className="label" x="38" y="135">
        Saved.
      </text>
      <Dots d="M190 112 C 202 96, 216 92, 232 98" head="M222 91 L 234 99 L 222 106" i={1} />
      <TodoCard x={244} y={36} i={2} />
    </Art>
  )
}

/** Step 3: Copy Prompt in the app, pasted into any agent. */
export function ArtStart() {
  return (
    <Art>
      <rect className="solid" x="22" y="46" width="136" height="40" rx="12" />
      <text className="on-solid" x="90" y="71" textAnchor="middle">
        Copy Prompt
      </text>
      <path className="paper" d="M138 76 l4 22 6-7 9 12 5-4-9-12 9-2z" />
      <rect className="dashed" x="22" y="118" width="190" height="38" rx="10" />
      <text className="mono" x="36" y="142">
        Start the to-do td_8f2k
      </text>
      <Dots d="M214 100 C 222 84, 232 78, 246 80" head="M236 72 L 248 81 L 236 88" i={1} />
      <rect className="paper" x="256" y="34" width="86" height="152" rx="14" />
      <rect className="soft arrive" x="272" y="50" width="58" height="22" rx="9" style={order(2)} />
      <g className="arrive" style={order(3)}>
        <rect className="grey" x="268" y="82" width="62" height="52" rx="10" />
        <path className="faint thick" d="M278 96h42M278 108h36M278 120h28" />
      </g>
      <g className="arrive" style={order(4)}>
        <circle className="soft" cx="280" cy="160" r="10" />
        <Tick d="M275 160l3.6 3.6 6.4-7.6" i={5} />
      </g>
    </Art>
  )
}

/** A to-do with the plan inside: the picture that stands for the whole product. */
function TodoCard({ x, y, i = 0 }: { x: number; y: number; i?: number }) {
  return (
    <g transform={`translate(${x} ${y})`}>
      <rect className="paper heavy" width="100" height="148" rx="13" />
      <rect className="paper" x="13" y="14" width="17" height="17" rx="5" />
      <Tick d="M17 22.5l3.6 3.6 6.2-7.4" i={i} />
      <path className="thick" d="M40 22.5h44" />
      <rect className="soft" x="11" y="44" width="78" height="92" rx="9" />
      <path className="plan" d="M22 62h54M22 80h44M22 98h50M22 116h34" />
    </g>
  )
}

/** Guide: your first to-do in five minutes. */
export function ArtFirst() {
  return (
    <Art>
      <circle className="paper" cx="66" cy="118" r="30" />
      <path d="M66 88v-9M58 77h16M88 96l6-6" />
      <path className="green" d="M66 118l11-13" strokeWidth="3" />
      <circle className="ink-fill" cx="66" cy="118" r="3" />
      <text className="pen" x="66" y="178" textAnchor="middle">
        5 minutes
      </text>
      <Dots d="M106 108 C 120 92, 134 88, 148 92" head="M139 84 L 150 93 L 138 99" i={1} />
      <g transform="translate(160 26)">
        <rect className="paper heavy" width="130" height="168" rx="16" />
        <rect className="paper" x="18" y="20" width="26" height="26" rx="7" />
        <Tick d="M24 33l5.5 5.5 9.5-11.5" i={2} width={3.6} />
        <path className="thick" d="M56 33h56" />
        <rect className="soft" x="16" y="62" width="98" height="90" rx="10" />
        <path className="plan" d="M30 82h70M30 100h56M30 118h64M30 136h40" />
      </g>
      <Sparkle x={316} y={52} />
      <Sparkle x={332} y={86} s={0.55} />
    </Art>
  )
}

/** Guide: write to-dos an agent can finish. A reminder beside a plan. */
export function ArtWrite() {
  const rows = ['goal', 'decided', 'ruled out', 'files', 'done when']
  return (
    <Art>
      <rect className="paper" x="20" y="74" width="124" height="46" rx="12" />
      <rect className="paper" x="34" y="89" width="16" height="16" rx="5" />
      <path className="thick" d="M60 97h68" />
      <text className="pen" x="82" y="148" textAnchor="middle">
        a reminder
      </text>
      <Dots d="M152 92 C 164 76, 178 72, 192 78" head="M182 70 L 194 79 L 182 86" i={1} />
      <rect className="paper heavy" x="204" y="14" width="138" height="170" rx="14" />
      <rect className="paper" x="218" y="28" width="16" height="16" rx="5" />
      <path className="thick" d="M244 36h82" />
      <rect className="soft" x="214" y="56" width="118" height="118" rx="10" />
      {rows.map((row, i) => (
        <g key={row} className="arrive" style={order(i + 2)}>
          <text className="tag" x="224" y={76 + i * 21}>
            {row}
          </text>
          <path className="plan" d={`M288 ${72.5 + i * 21}h${[34, 26, 34, 20, 30][i]}`} />
        </g>
      ))}
      <text className="pen" x="273" y="208" textAnchor="middle">
        a plan
      </text>
    </Art>
  )
}

/** Guide: switch agents without starting over. The to-do passes between two chats. */
export function ArtRelay() {
  return (
    <Art>
      <text className="pen" x="74" y="44" textAnchor="middle">
        out of usage
      </text>
      <rect className="paper" x="20" y="58" width="108" height="124" rx="14" />
      <text className="name" x="34" y="80">
        Claude Code
      </text>
      <rect className="soft" x="52" y="92" width="64" height="22" rx="9" />
      <rect className="grey" x="32" y="122" width="72" height="22" rx="9" />
      <rect className="soft" x="60" y="152" width="56" height="18" rx="8" />

      <path className="dots" d="M134 104 C 150 54, 210 54, 226 104" />
      <path className="dots-head" d="M214 98 L 227 106 L 230 91" />
      <g className="carry">
        <rect className="paper heavy" x="162" y="40" width="36" height="46" rx="7" />
        <path className="green" d="M168.5 52l2.6 2.6 4.6-5.4" strokeWidth="2.4" />
        <path className="plan" d="M170 64h20M170 72h16" />
      </g>

      <text className="pen" x="286" y="44" textAnchor="middle">
        carries on
      </text>
      <rect className="paper" x="232" y="58" width="108" height="124" rx="14" />
      <text className="name" x="246" y="80">
        Codex
      </text>
      <rect className="soft arrive" x="262" y="92" width="66" height="22" rx="9" style={order(2)} />
      <g className="arrive" style={order(3)}>
        <rect className="grey" x="244" y="122" width="78" height="40" rx="10" />
        <path className="faint thick" d="M254 136h56M254 148h40" />
      </g>
    </Art>
  )
}

/** Guide: get the most out of your list. The menu bar count, and Quick Add's keys. */
export function ArtHabits() {
  return (
    <Art>
      <rect className="paper" x="20" y="24" width="320" height="34" rx="11" />
      <circle className="faint-fill" cx="42" cy="41" r="5" />
      <path className="faint thick" d="M60 41h34M106 41h26" />
      <rect className="paper" x="284" y="31" width="20" height="20" rx="6" />
      <path className="green" d="M288.5 41l3.6 3.6 6.4-7.6" strokeWidth="2.6" />
      <circle className="solid" cx="320" cy="41" r="9" />
      <text className="on-solid small" x="320" y="45.5" textAnchor="middle">
        2
      </text>

      <rect className="paper heavy" x="196" y="72" width="144" height="126" rx="14" />
      <text className="tag" x="212" y="94">
        needs you
      </text>
      {[0, 1].map((i) => (
        <g key={i} className="arrive" style={order(i + 1)}>
          <rect className="soft" x="208" y={104 + i * 42} width="120" height="34" rx="9" />
          <text className="question" x="222" y={126 + i * 42}>
            ?
          </text>
          <path className="plan" d={`M238 ${121 + i * 42}h${i ? 62 : 74}`} />
        </g>
      ))}

      <g className="keys">
        <rect className="paper" x="20" y="104" width="38" height="38" rx="9" />
        <text className="key" x="39" y="129" textAnchor="middle">
          ⌃
        </text>
        <rect className="paper" x="66" y="104" width="38" height="38" rx="9" />
        <text className="key" x="85" y="129" textAnchor="middle">
          ⌥
        </text>
        <rect className="paper" x="112" y="104" width="68" height="38" rx="9" />
        <text className="key small" x="146" y="128" textAnchor="middle">
          space
        </text>
      </g>
      <text className="pen" x="100" y="172" textAnchor="middle">
        add one from anywhere
      </text>
    </Art>
  )
}

/** Guide: one list on all your computers. */
export function ArtDevices() {
  const list = (x: number, y: number) =>
    [0, 1, 2].map((i) => (
      <g key={i}>
        <rect className="paper thin" x={x} y={y + i * 20} width="10" height="10" rx="3" />
        {i === 0 && <Tick d={`M${x + 2} ${y + 5.5}l2.4 2.4 4.2-5`} i={3} width={2} />}
        <path className={i === 1 ? 'plan' : 'faint thick'} d={`M${x + 18} ${y + 5 + i * 20}h${[58, 70, 44][i]}`} />
      </g>
    ))
  return (
    <Art>
      <path className="soft stroke" d="M158 30v32a22 8 0 0 0 44 0v-32" />
      <ellipse className="soft stroke" cx="180" cy="30" rx="22" ry="8" />
      <path d="M158 46a22 8 0 0 0 44 0" />
      <Dots d="M150 44 C 118 44, 96 56, 88 78" head="M80 68 L 87 80 L 97 71" i={1} />
      <Dots d="M210 44 C 242 44, 264 54, 272 72" head="M263 65 L 273 74 L 280 62" i={2} />

      <rect className="paper heavy" x="24" y="88" width="124" height="80" rx="9" />
      <path className="heavy-line" d="M12 176h148" />
      {list(38, 102)}

      <rect className="paper heavy" x="212" y="82" width="124" height="84" rx="9" />
      <path d="M274 166v16M252 184h44" />
      {list(226, 98)}

      <text className="pen" x="180" y="212" textAnchor="middle">
        the same list
      </text>
    </Art>
  )
}

/** For the page that isn't there. */
export function ArtLost() {
  return (
    <Art>
      <rect className="dashed" x="110" y="34" width="140" height="152" rx="16" />
      <text className="question big" x="180" y="134" textAnchor="middle">
        ?
      </text>
      <Sparkle x={282} y={62} s={0.7} />
    </Art>
  )
}
