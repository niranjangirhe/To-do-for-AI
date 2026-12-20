import { Anatomy } from './Anatomy'

const REPO_URL = 'https://github.com/niranjangirhe/To-do-for-AI'
const PLAN_URL = `${REPO_URL}/blob/main/docs/PLAN.md`
const DESIGN_URL = `${REPO_URL}/blob/main/docs/DESIGN.md`

export default function App() {
  return (
    <div className="page">
      <a className="skip" href="#main">
        Skip to main content
      </a>
      <Header />

      <main id="main">
        <section className="hero" aria-labelledby="hero-title">
          <div className="hero-copy">
            <Mark className="hero-mark" />
            <h1 id="hero-title">a to-do list your AI can read</h1>
            <p className="subtitle">save ideas with all the context, pick them up in any agent</p>
            <div className="cta">
              <span className="btn" aria-disabled="true">
                coming soon
              </span>
              <p className="muted small">
                free and open source · macOS, Windows and Linux ·{' '}
                <a href={REPO_URL} target="_blank" rel="noreferrer">
                  watch on github
                </a>
              </p>
            </div>
          </div>
          <Demo />
        </section>

        <Separator />

        <section className="row" aria-labelledby="why">
          <h2 id="why">why</h2>
          <div className="row-body">
            <p>
              You and your agent work out exactly how a feature should be built. Then the chat
              ends, and all of it is gone. A to-do that says "add offline sync" is fine for you,
              but the next agent needs the goals, the decisions, the files, and what "done" means.
            </p>
            <p>
              So each to-do here keeps the full context behind it. Save it from Claude Code today,
              pick it up in Codex next month, and the agent starts right where you left off.
            </p>
          </div>
        </section>

        <Separator />

        <section className="values" aria-label="What it is">
          <div>
            <h2>Free</h2>
            <p>No account, no subscription. Install it and use it.</p>
          </div>
          <div>
            <h2>Open Source</h2>
            <p>Every line is on GitHub. Read it, change it, host it yourself.</p>
          </div>
          <div>
            <h2>Local</h2>
            <p>Your to-dos live in one database on your computer. Nothing goes to a cloud.</p>
          </div>
          <div>
            <h2>Any Agent</h2>
            <p>Claude Code, Codex, Antigravity, anything that speaks MCP, or the terminal.</p>
          </div>
        </section>

        <Separator />

        <section id="how" aria-labelledby="how-title">
          <h2 id="how-title" className="center">what's in a to-do</h2>
          <Anatomy />
        </section>

        <Separator />

        <section className="row" aria-labelledby="handoffs">
          <h2 id="handoffs">handoffs</h2>
          <div className="row-body split">
            <p>
              Hit your usage limit halfway through a feature? Ask your agent for a handoff. It
              writes down what's done, what's left, and where the code is, and another agent
              carries on without you explaining it all again.
            </p>
            <pre className="snippet" aria-label="Example handoff">
              <span className="c"># out of usage in claude code</span>
              {'\n'}
              <span className="p">$</span> codex "$(todo pull td_k2p7)"{'\n'}
              <span className="c">picked up td_k2p7: API done,{'\n'}UI and tests left. continuing…</span>
            </pre>
          </div>
        </section>

        <Separator />

        <section className="row" aria-labelledby="status">
          <h2 id="status">status</h2>
          <div className="row-body">
            <p>
              It's not ready yet. The design is written and the first version is being built in
              the open. You can read the{' '}
              <a href={PLAN_URL} target="_blank" rel="noreferrer">
                plan
              </a>{' '}
              and the{' '}
              <a href={DESIGN_URL} target="_blank" rel="noreferrer">
                design
              </a>
              , or{' '}
              <a href={REPO_URL} target="_blank" rel="noreferrer">
                watch the repo
              </a>{' '}
              to hear when it's out.
            </p>
            <p className="muted italic">
              Teams, hosted servers and screenshots in the context come after the first version.
            </p>
          </div>
        </section>
      </main>

      <Footer />
    </div>
  )
}

function Mark({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 64 64" aria-hidden="true">
      <rect x="6" y="6" width="52" height="52" rx="12" fill="var(--paper-2)" stroke="var(--ink)" strokeWidth="4" />
      <path
        d="M18 33l9 9 19-21"
        fill="none"
        stroke="var(--accent)"
        strokeWidth="7"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

function Header() {
  return (
    <header className="header">
      <a href={import.meta.env.BASE_URL} className="wordmark" aria-label="to-do for ai, home">
        <Mark className="wordmark-mark" />
        <span>to-do for ai</span>
      </a>
      <nav className="nav" aria-label="Main">
        <a href="#how" className="optional">
          how it works
        </a>
        <a href={PLAN_URL} target="_blank" rel="noreferrer">
          plan
        </a>
        <a href={REPO_URL} target="_blank" rel="noreferrer">
          github
        </a>
      </nav>
    </header>
  )
}

function Demo() {
  return (
    <figure className="demo">
      <div className="demo-window">
        <div className="demo-bar" aria-hidden="true">
          <span />
          <span />
          <span />
        </div>
        <pre aria-label="Example session">
          <span className="you">you</span>  we'll do offline sync after v2. save what we worked out.{'\n'}
          <span className="agent">claude</span>  saved td_8f2k "add offline sync to the mobile app"{'\n'}
          {'        '}<span className="c">summary · context: 3 decisions, 4 files</span>
          {'\n\n'}
          <span className="c">— a month later, in another agent —</span>
          {'\n\n'}
          <span className="you">you</span>  let's do the offline sync now.{'\n'}
          <span className="agent">codex</span>  pulled td_8f2k. starting from store.ts…
        </pre>
      </div>
      <figcaption className="muted small italic">a preview of how it will work. the real thing is still being built.</figcaption>
    </figure>
  )
}

function Separator() {
  return <hr className="sep" />
}

function Footer() {
  return (
    <footer className="footer">
      <nav aria-label="Footer" className="footer-nav">
        <a href={REPO_URL} target="_blank" rel="noreferrer">
          github
        </a>
        <span aria-hidden="true">·</span>
        <a href={PLAN_URL} target="_blank" rel="noreferrer">
          plan
        </a>
        <span aria-hidden="true">·</span>
        <a href={DESIGN_URL} target="_blank" rel="noreferrer">
          design
        </a>
      </nav>
      <p>made in the open</p>
    </footer>
  )
}
