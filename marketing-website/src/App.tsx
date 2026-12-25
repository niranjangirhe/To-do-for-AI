import { useEffect, useRef, useState } from 'react'
import { ArtLost } from './Art'
import { GuidePage, GuidesIndex } from './Guides'
import { Home } from './Home'
import { Mark } from './Icons'
import { Link } from './Link'
import { usePath, useScrollOnNavigate } from './router'
import { GUIDES, HOME_TITLE, findGuide, guidePath } from './routes'
import { LICENSE_URL, REPO_URL } from './release'
import { ThemeSwitch } from './Theme'

export default function App() {
  const path = usePath()
  useScrollOnNavigate()

  const guide = path.startsWith('guides/') ? findGuide(path.slice(7).replace(/\/$/, '')) : undefined
  const page =
    path === '' ? 'home' : path === 'guides/' || path === 'guides' ? 'guides' : guide ? 'guide' : 'lost'

  useEffect(() => {
    const title =
      page === 'home'
        ? HOME_TITLE
        : page === 'guides'
          ? 'Guides · To-do for AI'
          : guide
            ? `${guide.title[0].toUpperCase()}${guide.title.slice(1)} · To-do for AI`
            : 'Page not found · To-do for AI'
    document.title = title
  }, [page, guide])

  return (
    <>
      <a className="skip" href="#main">
        Skip to main content
      </a>
      <Header current={page} />
      {page === 'home' && <Home />}
      {page === 'guides' && <GuidesIndex />}
      {guide && <GuidePage key={guide.slug} guide={guide} />}
      {page === 'lost' && <Lost />}
      <Footer />
    </>
  )
}

function Header({ current }: { current: string }) {
  const mark = useRef<HTMLDivElement>(null)
  const [scrolled, setScrolled] = useState(false)

  // A line under the header once the page has moved, so it reads as a bar.
  useEffect(() => {
    const el = mark.current
    if (!el) return
    const observer = new IntersectionObserver(([entry]) => setScrolled(!entry.isIntersecting))
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  return (
    <>
      <div ref={mark} className="top-mark" aria-hidden="true" />
      <header className={`header ${scrolled ? 'header-scrolled' : ''}`}>
        <div className="wrap header-in">
          <Link to="" className="wordmark" aria-label="to-do for ai, home">
            <Mark />
            <span>to-do for ai</span>
          </Link>
          <nav aria-label="Main">
            <Link to="#uses" className="optional">
              what it does
            </Link>
            <Link to="#app" className="optional">
              the app
            </Link>
            <Link to="guides/" aria-current={current === 'guides' || current === 'guide' ? 'page' : undefined}>
              guides
            </Link>
            <Link to="#questions" className="optional">
              questions
            </Link>
            <a href={REPO_URL} className="optional-phone">
              github
            </a>
            <ThemeSwitch />
            <Link to="#download" className="btn btn-primary btn-small">
              download
            </Link>
          </nav>
        </div>
      </header>
    </>
  )
}

function Footer() {
  return (
    <footer className="footer">
      <div className="wrap footer-in">
        <div className="footer-about">
          <Link to="" className="wordmark" aria-label="to-do for ai, home">
            <Mark />
            <span>to-do for ai</span>
          </Link>
          <p>The to-do list you share with your AI agents. Free and open source.</p>
        </div>
        <nav aria-label="The app">
          <p className="pen">the app</p>
          <Link to="#uses">What it does</Link>
          <Link to="#app">A look at the app</Link>
          <Link to="#start">Get started</Link>
          <Link to="#questions">Questions</Link>
          <Link to="#download">Download</Link>
        </nav>
        <nav aria-label="Guides">
          <p className="pen">guides</p>
          {GUIDES.map((guide) => (
            <Link key={guide.slug} to={guidePath(guide.slug)}>
              {guide.title[0].toUpperCase() + guide.title.slice(1)}
            </Link>
          ))}
        </nav>
        <nav aria-label="The project">
          <p className="pen">the project</p>
          <a href={REPO_URL}>GitHub</a>
          <a href={`${REPO_URL}/issues`}>Report a problem</a>
          <a href={`${REPO_URL}/releases`}>Releases</a>
          <a href={LICENSE_URL}>MIT license</a>
        </nav>
      </div>
    </footer>
  )
}

function Lost() {
  return (
    <main id="main" className="lost wrap">
      <ArtLost />
      <h1>this page isn't on the list</h1>
      <p className="lead">It may have moved, or the link was mistyped.</p>
      <div className="cta-buttons">
        <Link to="" className="btn btn-primary">
          Go to the home page
        </Link>
        <Link to="guides/" className="btn btn-quiet">
          Read the guides
        </Link>
      </div>
    </main>
  )
}
