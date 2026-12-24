import { Anatomy } from './Anatomy'
import {
  LATEST_RELEASE_URL,
  MAC_DOWNLOAD_URL,
  MAC_FILENAME,
  RELEASE_NOTES_URL,
  RELEASES_URL,
  REPO_URL,
  VERSION,
  WINDOWS_DOWNLOAD_URL,
  WINDOWS_FILENAME,
  detectPlatform,
} from './release'

const platform = detectPlatform()

export default function App() {
  const heroDownloads =
    platform === 'windows'
      ? [
          { id: 'windows' as const, label: 'Download for Windows', href: WINDOWS_DOWNLOAD_URL },
          { id: 'mac' as const, label: 'Download for Mac', href: MAC_DOWNLOAD_URL },
        ]
      : [
          { id: 'mac' as const, label: 'Download for Mac', href: MAC_DOWNLOAD_URL },
          { id: 'windows' as const, label: 'Download for Windows', href: WINDOWS_DOWNLOAD_URL },
        ]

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
              <div className="cta-buttons">
                {heroDownloads.map((item, index) => (
                  <a
                    key={item.id}
                    className={`btn ${index === 0 ? 'btn-primary' : 'btn-secondary'}`}
                    href={item.href}
                  >
                    {item.id === 'mac' ? <AppleIcon /> : <WindowsIcon />}
                    <span>{item.label}</span>
                  </a>
                ))}
              </div>
              <div className="cta-meta muted small">
                <p>v{VERSION} · free and open source · macOS and Windows</p>
                <p className="cta-links">
                  <a href="#download">install steps</a>
                  <span aria-hidden="true">·</span>
                  <a href={RELEASE_NOTES_URL} target="_blank" rel="noreferrer">
                    release notes
                  </a>
                  <span aria-hidden="true">·</span>
                  <a href={LATEST_RELEASE_URL} target="_blank" rel="noreferrer">
                    all downloads
                  </a>
                </p>
              </div>
              <p className="muted small cta-note">
                Windows installer isn't signed yet: if Windows shows "Windows protected your PC",
                choose <strong>More info › Run anyway</strong>.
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

        <section id="download" className="row" aria-labelledby="download-title">
          <div>
            <h2 id="download-title">download</h2>
            <p className="muted small">
              version {VERSION} ·{' '}
              <a href={RELEASE_NOTES_URL} target="_blank" rel="noreferrer">
                release notes
              </a>
            </p>
          </div>
          <div className="row-body download-body">
            <div className="download-grid">
              <div className="download-card">
                <div className="download-card-head">
                  <h3>macOS</h3>
                  <span className="muted small">macOS 14 or later · Apple Silicon or Intel</span>
                </div>
                <a className="btn btn-primary" href={MAC_DOWNLOAD_URL}>
                  <AppleIcon />
                  <span>Download for Mac</span>
                </a>
                <p className="muted small download-meta">
                  <code>{MAC_FILENAME}</code>
                  <span>Signed and notarized</span>
                </p>
                <ol className="install-steps">
                  <li>
                    Open the disk image and drag <strong>To-do for AI</strong> into Applications.
                  </li>
                  <li>
                    Open the app and click <strong>Set Up</strong>.
                  </li>
                </ol>
              </div>

              <div className="download-card">
                <div className="download-card-head">
                  <h3>Windows</h3>
                  <span className="muted small">Windows 10 or 11 · no admin needed</span>
                </div>
                <a className="btn btn-primary" href={WINDOWS_DOWNLOAD_URL}>
                  <WindowsIcon />
                  <span>Download for Windows</span>
                </a>
                <p className="muted small download-meta">
                  <code>{WINDOWS_FILENAME}</code>
                  <span>Installs for the current user</span>
                </p>
                <p className="warning-note small">
                  The installer isn't signed yet, so Windows shows "Windows protected your PC" the
                  first time: choose <strong>More info › Run anyway</strong>.
                </p>
                <ol className="install-steps">
                  <li>
                    Run the installer. It installs for your user and adds To-do for AI to the Start
                    menu and tray.
                  </li>
                  <li>Follow the setup window to get started.</li>
                </ol>
              </div>
            </div>

            <p className="download-foot">
              Setup connects Claude Code, Codex and Antigravity, installs the <code>todo</code>{' '}
              command, and asks where to keep your list. Both apps update themselves.
            </p>
            <p className="muted small download-fallback">
              Just after a new release, the Windows installer can take a few minutes to appear. For
              checksums, older versions, or all files, see the{' '}
              <a href={LATEST_RELEASE_URL} target="_blank" rel="noreferrer">
                latest release
              </a>{' '}
              or{' '}
              <a href={RELEASES_URL} target="_blank" rel="noreferrer">
                all releases on GitHub
              </a>
              .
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

function AppleIcon() {
  return (
    <svg className="btn-icon" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
      <path d="M14.7 10.6c0-2 1.6-3 1.7-3.1-.9-1.4-2.4-1.6-2.9-1.6-1.2-.1-2.4.7-3 .7-.6 0-1.6-.7-2.6-.7-1.3 0-2.6.8-3.3 2-1.4 2.4-.4 6 1 8 .7 1 1.5 2 2.5 2 1 0 1.4-.6 2.6-.6s1.6.6 2.6.6c1.1 0 1.8-1 2.4-2 .8-1.1 1.1-2.2 1.1-2.3 0-.1-2.1-.8-2.1-3zM12.7 4.6c.5-.7.9-1.6.8-2.6-.8 0-1.8.5-2.3 1.2-.5.6-.9 1.6-.8 2.5.9.1 1.8-.4 2.3-1.1z" />
    </svg>
  )
}

function WindowsIcon() {
  return (
    <svg className="btn-icon" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
      <path d="M2.5 4.2 9.3 3.3v6.2H2.5V4.2zm7.8-1L17.5 2v7.5h-7.2V3.2zM2.5 10.5h6.8v6.2l-6.8-.9v-5.3zm7.8 0h7.2V18l-7.2-1v-6.5z" />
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
        <a href="#download">download</a>
        <a href={RELEASES_URL} target="_blank" rel="noreferrer" className="optional">
          releases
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
      <figcaption className="muted small italic">
        save the context in one agent, pick it up in another.
      </figcaption>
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
        <a href="#download">download</a>
        <span aria-hidden="true">·</span>
        <a href={RELEASES_URL} target="_blank" rel="noreferrer">
          releases
        </a>
        <span aria-hidden="true">·</span>
        <a href={REPO_URL} target="_blank" rel="noreferrer">
          github
        </a>
      </nav>
      <p>made in the open</p>
    </footer>
  )
}
