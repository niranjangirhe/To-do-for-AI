import type { ReactNode } from 'react'
import { Anatomy } from './Anatomy'
import { Box, HeroPicture } from './HeroPicture'
import {
  LICENSE_URL,
  MAC_DOWNLOAD_URL,
  RELEASE_NOTES_URL,
  RELEASES_URL,
  REPO_URL,
  VERSION,
  WINDOWS_DOWNLOAD_URL,
  detectPlatform,
} from './release'

const platform = detectPlatform()
const SHOT_BASE = `${import.meta.env.BASE_URL}screenshots/`

export default function App() {
  return (
    <>
      <a className="skip" href="#main">
        Skip to main content
      </a>
      <Header />

      <main id="main">
        <section className="hero wrap" aria-labelledby="hero-title">
          <h1 id="hero-title">the to-do list you share with your AI agents</h1>
          <p className="lead">
            Plan something with Claude Code or Codex, and save it as a to-do with the whole plan
            inside. Any agent can do the work later, without you explaining it again.
          </p>
          <HeroDownload />
          <HeroPicture />
        </section>

        <section className="why wrap" aria-labelledby="why-title">
          <div className="intro">
            <h2 id="why-title">a new chat knows nothing about the last one</h2>
            <p>
              You and your agent spend an hour working out how to build something. Then the chat
              ends, or you hit your usage limit, and the plan goes with it. A one-line to-do
              reminds you. It doesn't help the next agent.
            </p>
          </div>
          <div className="compare">
            <div>
              <p className="pen">with a normal to-do</p>
              <p className="list-row note">
                <Box />
                <span>Add dark mode</span>
              </p>
              <p className="pen">the next agent asks</p>
              <p className="bubble">
                Which colours do you want? Should there be a switch for it? Which page should I start
                with?
              </p>
            </div>
            <div>
              <p className="pen">with To-do for AI</p>
              <p className="list-row note note-full">
                <Box />
                <span>
                  Add dark mode
                  <small>dark grey, a switch in Settings, home page first</small>
                </span>
              </p>
              <p className="pen">the next agent starts</p>
              <p className="bubble">
                Dark grey with a switch in Settings, as you decided. I'll start with the home page.
              </p>
            </div>
          </div>
        </section>

        <section className="promise" aria-label="Free, open source, local and open to any agent">
          <div className="wrap promise-grid">
            <div>
              <h2>free</h2>
              <p>No account and no subscription.</p>
            </div>
            <div>
              <h2>open source</h2>
              <p>
                All the code is <a href={REPO_URL}>on GitHub</a> under the{' '}
                <a href={LICENSE_URL}>MIT license</a>.
              </p>
            </div>
            <div>
              <h2>local by default</h2>
              <p>
                Your list stays on your computer and works offline. Want it on{' '}
                <a href="#devices">all your computers</a>? You can do that too.
              </p>
            </div>
            <div>
              <h2>any agent</h2>
              <p>
                One-click setup for Claude Code, Codex and Antigravity. Other agents can connect
                over MCP.
              </p>
            </div>
          </div>
        </section>

        <section id="uses" className="wrap" aria-labelledby="uses-title">
          <h2 id="uses-title">what you can do with it</h2>
          <div className="uses">
            <Use
              when="Save an idea for later"
              who="you"
              says="We'll do this after the release. Save what we worked out."
            >
              Your agent writes the to-do for you: the goal, the decisions, the files, and when
              it counts as done.
            </Use>
            <Use
              when="Switch agents halfway"
              who="you"
              says="I'm almost out of usage. Write a handoff."
            >
              It notes what's done, what's left and where the code is. Open another agent and
              carry on.
            </Use>
            <Use
              when="Answer when an agent is stuck"
              who="agent"
              says="Should dark mode turn on by itself at night?"
            >
              The to-do moves to <strong>Needs you</strong> and you get a notification. Your answer
              is saved with it.
            </Use>
            <Use
              when="Keep what agents notice"
              who="agent"
              says="The login page also breaks on small screens. I added it to your list."
            >
              Problems found along the way go on your list, so they don't get lost in a chat.
            </Use>
          </div>
        </section>

        <section id="how" className="wrap" aria-labelledby="how-title">
          <h2 id="how-title" className="center">
            what's in a to-do
          </h2>
          <Anatomy />
        </section>

        <section id="app" className="app wrap" aria-labelledby="app-title">
          <div className="intro">
            <h2 id="app-title">see what every agent is doing</h2>
            <p>
              The app sorts your list by what needs you, what's running and what's ready to start.
              It's a native app on both Mac and Windows.
            </p>
          </div>
          <img
            className="shot-main"
            src={`${SHOT_BASE}mac-main.webp`}
            width={1120}
            height={700}
            loading="lazy"
            alt="The Mac app. The list is grouped into Needs you, Running and Ready to start. The open to-do shows a question from Claude Code with a box to answer it."
          />
          <div className="app-more">
            <div>
              <h3>Add a to-do from anywhere</h3>
              <p>
                Press <kbd>⌃⌥Space</kbd> on Mac or <kbd>Win+Alt+N</kbd> on Windows, type it, and go
                back to what you were doing.
              </p>
              <img
                src={`${SHOT_BASE}mac-quick-add.webp`}
                width={610}
                height={212}
                loading="lazy"
                alt="The Quick Add bar with a to-do typed in, and buttons to choose who it is for and its project."
              />
              <h3>Check on things at a glance</h3>
              <p>
                The menu bar on Mac and the tray on Windows show what's waiting for you and what's
                running.
              </p>
            </div>
            <img
              className="shot-panel"
              src={`${SHOT_BASE}mac-panel.webp`}
              width={430}
              height={649}
              loading="lazy"
              alt="The menu bar panel, with two questions under Needs you and two to-dos under Running."
            />
          </div>
        </section>

        <section id="devices" className="devices wrap" aria-labelledby="devices-title">
          <div>
            <h2 id="devices-title">one list on all your computers</h2>
            <p>
              Save a to-do on your Mac and start it on your Windows PC. Connect an online Postgres
              database you own, for example from Neon or Supabase, and every computer uses the same
              list.
            </p>
            <p>
              Paste the database address in Settings, test it, and bring your to-dos along. Changes
              from your other computers show up by themselves.
            </p>
          </div>
          <img
            src={`${SHOT_BASE}mac-your-list.webp`}
            width={940}
            height={480}
            loading="lazy"
            alt="The Your List page in Settings, with a choice between keeping the list only on this Mac and using an online database."
          />
        </section>

        <section id="questions" className="questions wrap" aria-labelledby="questions-title">
          <h2 id="questions-title">questions</h2>
          <div>
            <Question q="Which agents does it work with?">
              <p>
                Setup connects Claude Code, Codex, Antigravity and Antigravity IDE for you. Any
                other agent that supports MCP, the common way to give agents tools, can be added by
                hand with the command <code>todo mcp --agent &lt;name&gt;</code>.
              </p>
            </Question>
            <Question q="How do I start a to-do in an agent?">
              <p>
                Press <strong>Copy Prompt</strong> on the to-do and paste it into any connected
                agent. The agent then reads the full plan by itself.
              </p>
            </Question>
            <Question q="Does my answer restart the agent?">
              <p>
                No. Your answer is saved on the to-do, and the app gives you a prompt to paste when
                you want the work to continue.
              </p>
            </Question>
            <Question q="How do I set up an online list?">
              <p>
                Create a Postgres database with a provider such as Neon or Supabase and copy its
                address. In the app, open <strong>Settings › Your List</strong>, paste the address
                and test the connection. The app then offers to copy your to-dos there. Do the same
                on each computer. An online list needs an internet connection.
              </p>
            </Question>
            <Question q="Can my team share a list?">
              <p>
                Not yet. An online list is meant for one person's devices: anyone with the database
                address can read and change everything in it.
              </p>
            </Question>
            <Question q="Why does Windows warn me about the installer?" id="windows-warning">
              <p>
                The installer isn't signed yet, so Windows may show "Windows protected your PC".
                Choose <strong>More info</strong>, then <strong>Run anyway</strong>.
              </p>
            </Question>
            <Question q="How do I remove it?">
              <p>
                Use <strong>Settings › General › Uninstall…</strong>. It also removes To-do for AI
                from your agents. Your to-dos stay on your computer unless you choose to delete
                them.
              </p>
            </Question>
          </div>
        </section>

        <section id="download" className="download wrap" aria-labelledby="download-title">
          <h2 id="download-title">download to-do for ai</h2>
          <p>Open it, follow the setup, and your agents are connected.</p>
          <div className="download-options">
            <div>
              <DownloadButton os="mac" />
              <p className="fine">macOS 14 or later, Apple Silicon or Intel</p>
            </div>
            <div>
              <DownloadButton os="windows" />
              <p className="fine">
                Windows 10 or 11. <a href="#windows-warning" onClick={openWindowsWarning}>
                  Seeing a warning?
                </a>
              </p>
            </div>
          </div>
          <p className="fine">
            Version {VERSION}. <a href={RELEASE_NOTES_URL}>Release notes</a> and{' '}
            <a href={RELEASES_URL}>all downloads</a>
          </p>
        </section>
      </main>

      <footer className="footer wrap">
        <span>to-do for ai</span>
        <nav aria-label="Footer">
          <a href={REPO_URL}>GitHub</a>
          <a href={`${REPO_URL}/issues`}>Report a problem</a>
          <a href={LICENSE_URL}>MIT license</a>
        </nav>
      </footer>
    </>
  )
}

function Header() {
  return (
    <header className="header wrap">
      <a href={import.meta.env.BASE_URL} className="wordmark" aria-label="to-do for ai, home">
        <Mark />
        <span>to-do for ai</span>
      </a>
      <nav aria-label="Main">
        <a href="#uses" className="optional">
          what it does
        </a>
        <a href="#app" className="optional">
          the app
        </a>
        <a href="#questions" className="optional">
          questions
        </a>
        <a href={REPO_URL}>github</a>
        <a href="#download">download</a>
      </nav>
    </header>
  )
}

/** One button for the visitor's computer. Phones and Linux get both. */
function HeroDownload() {
  const other = platform === 'windows' ? 'mac' : 'windows'
  return (
    <div className="cta">
      <div className="cta-buttons">
        {platform === 'other' ? (
          <>
            <DownloadButton os="mac" />
            <DownloadButton os="windows" />
          </>
        ) : (
          <>
            <DownloadButton os={platform} />
            <a className="btn btn-quiet" href={REPO_URL}>
              View on GitHub
            </a>
          </>
        )}
      </div>
      <p className="fine">
        Free and open source.
        {platform !== 'other' && (
          <>
            {' '}
            Also for{' '}
            <a href={other === 'mac' ? MAC_DOWNLOAD_URL : WINDOWS_DOWNLOAD_URL}>
              {other === 'mac' ? 'Mac' : 'Windows'}
            </a>
            .
          </>
        )}
      </p>
    </div>
  )
}

function DownloadButton({ os }: { os: 'mac' | 'windows' }) {
  return (
    <a className="btn btn-primary" href={os === 'mac' ? MAC_DOWNLOAD_URL : WINDOWS_DOWNLOAD_URL}>
      {os === 'mac' ? <AppleIcon /> : <WindowsIcon />}
      <span>Download for {os === 'mac' ? 'Mac' : 'Windows'}</span>
    </a>
  )
}

function Use(props: { when: string; who: 'you' | 'agent'; says: string; children: ReactNode }) {
  return (
    <article className="use">
      <h3>{props.when}</h3>
      <div>
        <p className="pen">{props.who === 'you' ? 'you say' : 'your agent says'}</p>
        <p className={`bubble ${props.who === 'you' ? 'bubble-you' : ''}`}>{props.says}</p>
      </div>
      <p className="use-result">{props.children}</p>
    </article>
  )
}

/** A link to a closed question scrolls to it but doesn't open it by itself. */
function openWindowsWarning() {
  document.getElementById('windows-warning')?.setAttribute('open', '')
}

function Question({ q, id, children }: { q: string; id?: string; children: ReactNode }) {
  return (
    <details id={id}>
      <summary>{q}</summary>
      {children}
    </details>
  )
}

function Mark() {
  return (
    <svg className="mark" viewBox="0 0 64 64" aria-hidden="true">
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
