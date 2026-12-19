import { useState } from 'react'

const REPO_URL = 'https://github.com/niranjangirhe/To-do-for-AI'

export default function App() {
  return (
    <>
      <Nav />
      <main>
        <Hero />
        <Problem />
        <HowItWorks />
        <Anatomy />
        <UseCases />
        <Handoff />
        <WorksWith />
        <OpenSource />
        <Roadmap />
        <FinalCta />
      </main>
      <Footer />
    </>
  )
}

/* ------------------------------------------------------------------ */
/* Shared bits                                                         */
/* ------------------------------------------------------------------ */

function Logo() {
  return (
    <a className="logo" href="#top" aria-label="To-do for AI home">
      <svg viewBox="0 0 64 64" width="28" height="28" aria-hidden="true">
        <defs>
          <linearGradient id="logo-g" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" stopColor="#8b7cff" />
            <stop offset="1" stopColor="#3dd6c6" />
          </linearGradient>
        </defs>
        <rect x="4" y="4" width="56" height="56" rx="14" fill="url(#logo-g)" />
        <path
          d="M19 33l9 9 17-19"
          fill="none"
          stroke="#0b0d12"
          strokeWidth="6"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
      <span>To-do for AI</span>
    </a>
  )
}

function GitHubIcon() {
  return (
    <svg viewBox="0 0 16 16" width="18" height="18" aria-hidden="true" fill="currentColor">
      <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z" />
    </svg>
  )
}

function SectionHeader({ eyebrow, title, lead }: { eyebrow: string; title: string; lead?: string }) {
  return (
    <header className="section-header">
      <p className="eyebrow">{eyebrow}</p>
      <h2>{title}</h2>
      {lead && <p className="lead">{lead}</p>}
    </header>
  )
}

type Line = { who: 'you' | 'agent' | 'shell' | 'out' | 'comment'; name?: string; text: string }

function Terminal({ title, lines }: { title: string; lines: Line[] }) {
  return (
    <figure className="terminal" aria-label={title}>
      <div className="terminal-bar">
        <span className="dot" />
        <span className="dot" />
        <span className="dot" />
        <figcaption>{title}</figcaption>
      </div>
      <pre>
        {lines.map((l, i) => (
          <div key={i} className={`line line-${l.who}`}>
            {l.who === 'you' && <span className="prompt you">you ›</span>}
            {l.who === 'agent' && <span className="prompt agent">{l.name} ›</span>}
            {l.who === 'shell' && <span className="prompt shell">$</span>}
            <span className="text">{l.text}</span>
          </div>
        ))}
      </pre>
    </figure>
  )
}

/* ------------------------------------------------------------------ */
/* Sections                                                            */
/* ------------------------------------------------------------------ */

function Nav() {
  return (
    <nav className="nav">
      <div className="container nav-inner">
        <Logo />
        <div className="nav-links">
          <a href="#how">How it works</a>
          <a href="#use-cases">Use cases</a>
          <a href="#open-source">Open source</a>
          <a href="#roadmap">Roadmap</a>
        </div>
        <a className="btn btn-ghost btn-sm" href={REPO_URL} target="_blank" rel="noreferrer">
          <GitHubIcon />
          <span>GitHub</span>
        </a>
      </div>
    </nav>
  )
}

function Hero() {
  return (
    <section className="hero" id="top">
      <div className="glow" aria-hidden="true" />
      <div className="container hero-inner">
        <div className="hero-copy">
          <p className="badge">
            <span className="pulse" aria-hidden="true" />
            Coming soon · Open source
          </p>
          <h1>
            Never lose <span className="gradient-text">the context.</span>
          </h1>
          <p className="hero-lead">
            A to-do list shared by you and all your AI agents. Every item carries the full context
            behind it, so any agent can pick it up later, right where you left off.
          </p>
          <div className="hero-ctas">
            <a className="btn btn-primary" href={REPO_URL} target="_blank" rel="noreferrer">
              <GitHubIcon />
              Follow on GitHub
            </a>
            <a className="btn btn-ghost" href="#how">
              See how it works
            </a>
          </div>
          <p className="hero-works">
            Works with <strong>Claude Code</strong>, <strong>Codex</strong>,{' '}
            <strong>Antigravity</strong> and any MCP-compatible agent.
          </p>
        </div>
        <ItemCard />
      </div>
    </section>
  )
}

function ItemCard() {
  return (
    <article className="item-card" aria-label="Example to-do with context">
      <div className="item-head">
        <span className="chip chip-todo">to-do</span>
        <span className="item-id">td_8f2k</span>
        <span className="chip chip-status">open</span>
      </div>
      <h3 className="item-title">Add offline sync to the mobile app</h3>
      <p className="item-notes">Do it after the v2 release.</p>

      <div className="item-block">
        <p className="item-label">
          Summary <span className="for">for agents</span>
        </p>
        <p className="item-summary">
          Queue writes locally and reconcile on reconnect. Last-write-wins per field; CRDTs ruled
          out for v1.
        </p>
      </div>

      <div className="item-block">
        <p className="item-label">
          Context <span className="for">context.md · v3</span>
        </p>
        <ul className="item-context">
          <li>
            <span className="k">Goal</span> Edits made offline are never lost
          </li>
          <li>
            <span className="k">Decided</span> Last-write-wins per field
          </li>
          <li>
            <span className="k">Rejected</span> CRDTs: too heavy for v1
          </li>
          <li>
            <span className="k">Files</span> <code>src/data/store.ts</code>
          </li>
          <li>
            <span className="k">Done when</span> Airplane-mode edits sync on reconnect
          </li>
        </ul>
      </div>

      <div className="item-block">
        <p className="item-label">Progress</p>
        <ol className="timeline">
          <li>
            <span className="who agent">claude-code</span> created, with context from the session
          </li>
          <li>
            <span className="who human">you</span> set it for after v2
          </li>
          <li className="pending">
            <span className="who agent">codex</span> waiting to be picked up…
          </li>
        </ol>
      </div>
    </article>
  )
}

function Problem() {
  const points = [
    {
      title: 'The context dies with the chat',
      body: 'You and your agent work out exactly how a feature should be built. The session ends, and all of it is gone.',
    },
    {
      title: 'Notes are written for people',
      body: 'A one-line reminder is enough for you. An agent needs the goals, decisions, files and what "done" means.',
    },
    {
      title: 'Every tool starts from zero',
      body: 'Switch from one agent to another and you explain everything again, from the beginning.',
    },
  ]
  return (
    <section className="section">
      <div className="container">
        <SectionHeader
          eyebrow="The problem"
          title="Your best ideas disappear when the chat ends."
          lead="AI agents are great at doing the work. They are terrible at remembering what you decided last week."
        />
        <div className="grid-3">
          {points.map((p) => (
            <div className="card" key={p.title}>
              <h3>{p.title}</h3>
              <p>{p.body}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

function HowItWorks() {
  const steps: { n: string; title: string; body: string; lines: Line[] }[] = [
    {
      n: '01',
      title: 'Capture',
      body: 'Ask your agent to save the idea. It writes a title, a short summary and the full context from your conversation.',
      lines: [
        { who: 'you', text: "We'll do offline sync after v2. Save what we worked out." },
        { who: 'agent', name: 'claude-code', text: 'Saved td_8f2k "Add offline sync to the mobile app"' },
        { who: 'out', text: '         summary · context (3 decisions, 4 files) · project: acme-mobile' },
      ],
    },
    {
      n: '02',
      title: 'Park',
      body: 'It waits in your list with everything attached. Agents scan titles and summaries to find the right item without reading everything.',
      lines: [
        { who: 'shell', text: 'todo ls' },
        { who: 'out', text: 'td_8f2k  open  Add offline sync to the mobile app' },
        { who: 'out', text: '              Queue writes locally, reconcile on reconnect…' },
        { who: 'out', text: 'td_3m9q  open  Rate-limit the public API' },
      ],
    },
    {
      n: '03',
      title: 'Pull',
      body: 'When you are ready, pull it into any agent. It starts with the full context instead of a blank chat.',
      lines: [
        { who: 'you', text: "Let's do the offline sync now." },
        { who: 'agent', name: 'codex', text: 'Pulled td_8f2k. Starting from the queue design in store.ts…' },
      ],
    },
    {
      n: '04',
      title: 'Finish',
      body: 'Agents add progress as they go and close the item with what was done and where. Nothing is overwritten.',
      lines: [
        { who: 'agent', name: 'codex', text: 'progress: write queue + tests done' },
        { who: 'agent', name: 'codex', text: 'done: merged in PR #42, see src/sync/' },
      ],
    },
  ]
  return (
    <section className="section" id="how">
      <div className="container">
        <SectionHeader
          eyebrow="How it works"
          title="Save it once. Pick it up anywhere."
          lead="Your agents use it through their built-in connectors. You use it through them, or from the terminal."
        />
        <div className="steps">
          {steps.map((s) => (
            <div className="step" key={s.n}>
              <div className="step-copy">
                <span className="step-n">{s.n}</span>
                <h3>{s.title}</h3>
                <p>{s.body}</p>
              </div>
              <Terminal title={s.title} lines={s.lines} />
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

function Anatomy() {
  const parts = [
    { name: 'Title', who: 'for you', body: 'What needs doing, in a few words.' },
    { name: 'Notes', who: 'for you', body: 'A short note you can read at a glance.' },
    {
      name: 'Summary',
      who: 'for agents',
      body: 'A few sentences agents read first to find the right item, without loading everything.',
    },
    {
      name: 'Context',
      who: 'for agents',
      body: 'The full write-up: goals, decisions, rejected ideas, files, and what "done" means. Every version is kept.',
    },
    {
      name: 'Progress',
      who: 'for both',
      body: 'A timeline that is only ever added to. Agents name their own steps; the last one says what was done and where.',
    },
    {
      name: 'Author',
      who: 'for both',
      body: 'Every change records who made it: you, or which agent.',
    },
  ]
  return (
    <section className="section section-alt">
      <div className="container">
        <SectionHeader
          eyebrow="What's in an item"
          title="A to-do, written for both of you."
          lead="Short parts for you to read at a glance. Detailed parts for agents to act on."
        />
        <div className="grid-3">
          {parts.map((p) => (
            <div className="card anatomy" key={p.name}>
              <div className="anatomy-head">
                <h3>{p.name}</h3>
                <span className={`for-tag ${p.who.replace(' ', '-')}`}>{p.who}</span>
              </div>
              <p>{p.body}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

const USE_CASES = {
  'You → agent': [
    {
      title: 'Park an idea with its full context',
      body: '"We\'ll do this next month. Save everything we just worked out."',
    },
    {
      title: 'Build a spec over time',
      body: 'Discuss a feature across many sessions. Each one adds to the same item, so the agent starts with all of it.',
    },
    {
      title: 'Hand it to the right agent',
      body: 'Mark an item for a specific agent, so the right one picks it up.',
    },
  ],
  'Agent → you': [
    {
      title: 'Findings that would get lost',
      body: '"While fixing X, I noticed Y is broken." Filed with context instead of buried in chat.',
    },
    {
      title: 'Questions that need you',
      body: 'The agent reaches a decision only you can make, writes it down, and you answer when you are back.',
    },
    {
      title: 'Things to check',
      body: '"Done. Please test the payment flow on staging before release."',
    },
  ],
  'Agent → agent': [
    {
      title: 'Switch tools at a usage limit',
      body: 'Out of usage in one agent? Hand off and continue in another without explaining again.',
    },
    {
      title: 'Same agent, new session',
      body: 'Context window full or the day is over. The agent saves its place; the next session picks up.',
    },
    {
      title: 'Planner and worker',
      body: 'A strong model plans and writes detailed to-dos. A faster one works through them.',
    },
  ],
} as const

type Direction = keyof typeof USE_CASES

function UseCases() {
  const directions = Object.keys(USE_CASES) as Direction[]
  const [active, setActive] = useState<Direction>(directions[0])
  return (
    <section className="section" id="use-cases">
      <div className="container">
        <SectionHeader
          eyebrow="Use cases"
          title="Between you and your agents, in every direction."
        />
        <div className="tabs" role="tablist" aria-label="Use case direction">
          {directions.map((d) => (
            <button
              key={d}
              role="tab"
              id={`tab-${d}`}
              aria-selected={active === d}
              aria-controls="use-case-panel"
              className={`tab ${active === d ? 'active' : ''}`}
              onClick={() => setActive(d)}
            >
              {d}
            </button>
          ))}
        </div>
        <div className="grid-3" role="tabpanel" id="use-case-panel" aria-labelledby={`tab-${active}`}>
          {USE_CASES[active].map((u) => (
            <div className="card" key={u.title}>
              <h3>{u.title}</h3>
              <p>{u.body}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

function Handoff() {
  return (
    <section className="section section-alt">
      <div className="container split">
        <div>
          <p className="eyebrow">Handoffs</p>
          <h2>Switch AI tools without starting over.</h2>
          <p className="lead">
            A handoff passes half-finished work from one agent to another: what's done, what's
            left, the current state of the code, and what to watch out for.
          </p>
          <ul className="checks">
            <li>Hit a usage limit and keep going in another agent</li>
            <li>Records the branch, last commit and changed files</li>
            <li>Shows who picked it up, and when</li>
          </ul>
        </div>
        <Terminal
          title="Handoff"
          lines={[
            { who: 'comment', text: '# usage limit reached in Claude Code' },
            { who: 'agent', name: 'claude-code', text: 'Handoff td_k2p7 created for codex' },
            { who: 'out', text: '         done: API + migrations · left: UI, tests' },
            { who: 'out', text: '         branch feature/sync · 3 files changed' },
            { who: 'shell', text: 'codex "$(todo pull td_k2p7)"' },
            { who: 'agent', name: 'codex', text: 'Picked up td_k2p7. Continuing with the UI…' },
          ]}
        />
      </div>
    </section>
  )
}

function WorksWith() {
  const tools = [
    { name: 'Claude Code', note: 'MCP connector + slash commands' },
    { name: 'Codex', note: 'MCP connector' },
    { name: 'Antigravity', note: 'MCP connector' },
    { name: 'Any MCP agent', note: 'Connect by URL' },
    { name: 'Terminal', note: 'The todo CLI' },
  ]
  return (
    <section className="section">
      <div className="container">
        <SectionHeader
          eyebrow="Works with"
          title="One list for you and all your AIs."
          lead="Not tied to any AI vendor. Your project knowledge stays with you, whichever agent you use."
        />
        <div className="tools">
          {tools.map((t) => (
            <div className="tool" key={t.name}>
              <strong>{t.name}</strong>
              <span>{t.note}</span>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

function OpenSource() {
  const points = [
    {
      title: 'Open source',
      body: 'All of the code is public. Read it, change it, contribute to it.',
    },
    {
      title: 'Runs on your machine',
      body: 'One install for macOS, Windows or Linux gives you a small background server and the todo CLI.',
    },
    {
      title: 'Your data stays yours',
      body: 'Everything lives in one local database on your computer. No account, no cloud required.',
    },
    {
      title: 'Self-host it',
      body: 'The same server can run anywhere. Point your agents and CLI at its URL instead of localhost.',
    },
  ]
  return (
    <section className="section section-alt" id="open-source">
      <div className="container">
        <SectionHeader
          eyebrow="Open source"
          title="Yours to run, yours to keep."
        />
        <div className="grid-4">
          {points.map((p) => (
            <div className="card" key={p.title}>
              <h3>{p.title}</h3>
              <p>{p.body}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

function Roadmap() {
  return (
    <section className="section" id="roadmap">
      <div className="container">
        <SectionHeader eyebrow="Roadmap" title="Where it's going." />
        <div className="roadmap">
          <div className="card roadmap-col now">
            <p className="roadmap-tag">V1 · coming soon</p>
            <ul>
              <li>To-dos and handoffs with summary, context and progress</li>
              <li>Connectors for Claude Code, Codex and Antigravity</li>
              <li>The todo CLI</li>
              <li>Projects linked to your git repositories</li>
              <li>Installers for macOS, Windows and Linux</li>
            </ul>
          </div>
          <div className="card roadmap-col later">
            <p className="roadmap-tag">Later</p>
            <ul>
              <li>Team collaboration</li>
              <li>Hosted servers and handoffs across machines</li>
              <li>Use from chat apps and mobile</li>
              <li>Images, screenshots and other files in the context</li>
              <li>A web app for managing your list</li>
            </ul>
          </div>
        </div>
      </div>
    </section>
  )
}

function FinalCta() {
  return (
    <section className="section final">
      <div className="container final-inner">
        <h2>
          Coming soon. <span className="gradient-text">Follow along.</span>
        </h2>
        <p className="lead">
          To-do for AI is being built in the open. Watch the repository to hear when the first
          version is ready.
        </p>
        <a className="btn btn-primary" href={REPO_URL} target="_blank" rel="noreferrer">
          <GitHubIcon />
          Watch on GitHub
        </a>
      </div>
    </section>
  )
}

function Footer() {
  return (
    <footer className="footer">
      <div className="container footer-inner">
        <Logo />
        <p>An open-source to-do list for you and your AI agents.</p>
        <a href={REPO_URL} target="_blank" rel="noreferrer">
          GitHub
        </a>
      </div>
    </footer>
  )
}
