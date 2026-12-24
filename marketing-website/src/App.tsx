import { Anatomy } from './Anatomy'
import {
  LATEST_RELEASE_URL,
  LICENSE_URL,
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
const SHOT_BASE = `${import.meta.env.BASE_URL}screenshots/`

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
            <p>
              Every line is on GitHub under the{' '}
              <a href={LICENSE_URL} target="_blank" rel="noreferrer">
                MIT license
              </a>
              . Read it, change it, build it yourself.
            </p>
          </div>
          <div>
            <h2>Local by Default</h2>
            <p>
              Runs in a private database on your computer and works offline, or in an online
              Postgres you own.
            </p>
          </div>
          <div>
            <h2>Any Agent</h2>
            <p>
              One-click setup for Claude Code, Codex, Antigravity and Antigravity IDE. Manual MCP
              setup for other clients.
            </p>
          </div>
        </section>

        <Separator />

        <section id="features" className="features-section" aria-labelledby="features-title">
          <div className="row">
            <h2 id="features-title">features</h2>
            <div className="row-body">
              <p>
                Built as native desktop apps for Mac and Windows, with your agents connected over
                MCP in the background. Everything revolves around what needs your attention first.
              </p>
            </div>
          </div>

          <figure className="shot-showcase">
            <img
              src={`${SHOT_BASE}mac-main.webp`}
              width={1120}
              height={700}
              alt="To-do for AI on macOS showing the sidebar with status and project filters, the list grouped into Needs you, Running and Ready to start, and an inline question from Claude Code with a reply box."
            />
            <figcaption className="muted small italic">
              the Mac app: Needs you, Running and Ready to start, with an agent's question ready to
              answer. Windows gets its own native app with the same flow.
            </figcaption>
          </figure>

          <div className="feature-grid">
            <article className="feature-card">
              <h3>Your agents ask, you answer</h3>
              <p>
                When an agent reaches a decision only you can make, the to-do moves to{' '}
                <strong>Needs you</strong> and a notification arrives with a reply box. Answer from
                the banner or inside the app: your reply is saved on the to-do and moves it back to
                ready. Answering doesn't wake a sleeping agent on its own, so the app gives you the
                one-line prompt to paste when you want it to continue.
              </p>
            </article>

            <article className="feature-card">
              <h3>Native apps for Mac and Windows</h3>
              <p>
                Real native windows — SwiftUI on Mac and WPF on Windows, never a web wrapper. Your
                list stays ordered by <strong>Needs you</strong>, <strong>Running</strong>, and{' '}
                <strong>Ready to start</strong>, with completed items in <strong>Done</strong>.
                Create, edit and finish to-dos with Undo, and filter by status and project
                together.
              </p>
            </article>

            <article className="feature-card">
              <h3>Start work in any agent</h3>
              <p>
                Press <strong>Copy Prompt</strong> (<kbd>⇧⌘C</kbd> on Mac, <kbd>Ctrl+Shift+C</kbd>{' '}
                on Windows, <kbd>C</kbd> on the web page) to copy{' '}
                <code className="nowrap">Start the to-do td_…</code>. Paste that single line into
                any connected agent and it pulls the summary, full context and progress over MCP.
              </p>
            </article>

            <article className="feature-card">
              <h3>Know who did what</h3>
              <p>
                Every change records whether you made it or which agent and chat session did.
                Progress is only ever added to, and every version of the context is kept so earlier
                decisions are never lost.
              </p>
            </article>
          </div>

          <div className="shortcut-showcase">
            <div className="shortcut-copy">
              <h3>Always one shortcut away</h3>
              <p>
                To-do for AI lives in the Mac menu bar and the Windows tray, showing how many
                to-dos wait on you and what your agents are running without leaving your editor.
              </p>
              <p>
                Press <kbd>⌃⌥Space</kbd> on Mac or <kbd>Win+Alt+N</kbd> on Windows from any app to
                open <strong>Quick Add</strong>. Jot down a title, pick who it is for or choose a
                project, and press <kbd>⌘Return</kbd> (<kbd>Ctrl+Enter</kbd> on Windows) to add it
                and copy the agent prompt in one keystroke.
              </p>
            </div>
            <div className="shortcut-shots">
              <figure className="shot-panel">
                <img
                  src={`${SHOT_BASE}mac-panel.webp`}
                  width={430}
                  height={649}
                  loading="lazy"
                  alt="Menu bar panel showing Needs you questions, Running tasks with their latest steps, and quick commands."
                />
                <figcaption className="muted small italic">
                  menu bar panel (tray panel on Windows)
                </figcaption>
              </figure>
              <figure className="shot-quickadd">
                <img
                  src={`${SHOT_BASE}mac-quick-add.webp`}
                  width={610}
                  height={212}
                  loading="lazy"
                  alt="Floating Quick Add bar with a typed task title, assignee and project chips, and keyboard hints."
                />
                <figcaption className="muted small italic">
                  Quick Add from anywhere: ⌃⌥Space on Mac, Win+Alt+N on Windows
                </figcaption>
              </figure>
            </div>
          </div>

          <div className="extras-grid" aria-label="More details">
            <div>
              <h3>One-click agent setup</h3>
              <p className="muted small">
                Connects Claude Code, Codex, Antigravity and Antigravity IDE directly. Other MCP
                clients use <code>todo mcp</code>, and <code>todo add</code> adds items from
                scripts.
              </p>
            </div>
            <div>
              <h3>Forgiving search</h3>
              <p className="muted small">
                Finds parts of words, common words, and words with or without accents across titles,
                notes, summaries and context.
              </p>
            </div>
            <div>
              <h3>Web page &amp; palette</h3>
              <p className="muted small">
                Run <code>todo open</code> for a clean browser view with single-key shortcuts and a
                command palette (<kbd>⌘K</kbd> or <kbd>Ctrl+K</kbd>).
              </p>
            </div>
            <div>
              <h3>Updates &amp; clean uninstall</h3>
              <p className="muted small">
                Both desktop apps update themselves in the background, and uninstalling from
                Settings removes agent entries, startup items and <code>todo</code> cleanly.
              </p>
            </div>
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
              writes down what's done, what's left, and where the code is. Copy the prompt into
              another agent and carry on without explaining it all again.
            </p>
            <pre className="snippet" aria-label="Example handoff">
              <span className="c"># out of usage in claude code</span>
              {'\n'}
              <span className="p">$</span> codex "Start the to-do td_k2p7"{'\n'}
              <span className="c">pulled td_k2p7: API done,{'\n'}UI and tests left. continuing…</span>
            </pre>
          </div>
        </section>

        <Separator />

        <section id="where" className="row" aria-labelledby="where-title">
          <h2 id="where-title">where your list is kept</h2>
          <div className="row-body where-body">
            <p>
              By default, your list lives on your own computer. The app runs a small private
              Postgres database locally — there is nothing to set up, it works offline, and only
              programs on your computer can reach it.
            </p>
            <p>
              To use one list across your Mac and Windows computers, point{' '}
              <strong>Settings › Your List</strong> at an online Postgres database you own. Test
              the connection before switching, and choose whether to copy your existing to-dos
              along. While you have the list open, changes made on your other devices appear by
              themselves.
            </p>

            <figure className="shot-inline">
              <img
                src={`${SHOT_BASE}mac-your-list.webp`}
                width={940}
                height={480}
                loading="lazy"
                alt="Settings › Your List inside the Mac main window, showing Only on this Mac in use and the option to use an online database you own."
              />
              <figcaption className="muted small italic">
                Settings › Your List: keep everything on one computer, or connect a Postgres you
                own.
              </figcaption>
            </figure>

            <ul className="limits-list muted small">
              <li>
                Online databases were tested with Neon. If an idle database goes to sleep after
                about five quiet minutes, changes show up as soon as you return to the list.
              </li>
              <li>
                Built for one person's devices: anyone with the database address can read and
                change the whole list. Team accounts and permissions aren't built yet.
              </li>
              <li>
                Copying between lists is a one-time copy of to-dos the target list doesn't have
                yet, not two-way sync between two lists. Switching leaves the list you leave
                untouched.
              </li>
            </ul>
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
              Setup connects Claude Code, Codex, Antigravity and Antigravity IDE, installs the{' '}
              <code>todo</code> command, and asks where to keep your list. Both apps update
              themselves.
            </p>
            <p className="muted small download-fallback">
              Right after a release, the Windows installer can take a few minutes to appear. For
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
        <a href="#features" className="optional">
          features
        </a>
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
          <span className="you">you</span>  Start the to-do td_8f2k{'\n'}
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
        <a href="#features">features</a>
        <span aria-hidden="true">·</span>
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
