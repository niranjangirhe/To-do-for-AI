import { useEffect, useState, type ComponentType } from 'react'
import { ArtDevices, ArtFirst, ArtHabits, ArtRelay, ArtWrite } from './Art'
import { Reveal } from './Reveal'
import { Link } from './Link'
import { GUIDES, guidePath, type GuideMeta } from './routes'
import { sections as firstToDo } from './guides/first-to-do'
import { sections as getMore } from './guides/get-more'
import { sections as goodToDos } from './guides/good-to-dos'
import { sections as handoffs } from './guides/handoffs'
import { sections as onlineList } from './guides/online-list'
import type { Section } from './guides/parts'

const COVERS: Record<string, ComponentType> = {
  'first-to-do': ArtFirst,
  'good-to-dos': ArtWrite,
  handoffs: ArtRelay,
  'get-more': ArtHabits,
  'online-list': ArtDevices,
}

const CONTENT: Record<string, Section[]> = {
  'first-to-do': firstToDo,
  'good-to-dos': goodToDos,
  handoffs,
  'get-more': getMore,
  'online-list': onlineList,
}

/** A guide as a card: its drawing, what it is about and how long it takes. */
export function GuideCard({
  guide,
  delay = 0,
  wide = false,
  heading: Heading = 'h3',
}: {
  guide: GuideMeta
  delay?: number
  /** Drawing beside the words instead of above them. */
  wide?: boolean
  heading?: 'h2' | 'h3'
}) {
  const Cover = COVERS[guide.slug]
  return (
    <Reveal as="article" className={`guide-card ${wide ? 'guide-card-wide' : ''}`} delay={delay}>
      <Link to={guidePath(guide.slug)} aria-label={`Read the guide: ${guide.title}`}>
        <div className="guide-cover">
          <Cover />
        </div>
        <div className="guide-words">
          <p className="pen">{guide.kicker}</p>
          <Heading>{guide.title}</Heading>
          <p className="guide-about">{guide.description}</p>
          <p className="guide-time">
            {guide.minutes} minute read <span aria-hidden="true">→</span>
          </p>
        </div>
      </Link>
    </Reveal>
  )
}

export function GuidesIndex() {
  const [first, ...rest] = GUIDES
  return (
    <main id="main" className="guides-page">
      <section className="wrap page-head" aria-labelledby="guides-title">
        <p className="pen">short reads, one thing each</p>
        <h1 id="guides-title">guides</h1>
        <p className="lead">
          How to start, how to write to-dos an agent can finish, and how to get the most out of
          your list. Read them in order, or pick the one you need.
        </p>
      </section>

      <section className="wrap" aria-label="All guides">
        <GuideCard guide={first} wide heading="h2" />
        <div className="guide-grid guide-grid-all">
          {rest.map((guide, i) => (
            <GuideCard key={guide.slug} guide={guide} heading="h2" delay={(i % 2) * 90} />
          ))}
        </div>
      </section>

      <GetTheApp />
    </main>
  )
}

export function GuidePage({ guide }: { guide: GuideMeta }) {
  const sections = CONTENT[guide.slug]
  const Cover = COVERS[guide.slug]
  const index = GUIDES.indexOf(guide)
  const next = GUIDES[(index + 1) % GUIDES.length]
  const current = useCurrentSection(sections)

  return (
    <main id="main" className="guide-page">
      <div className="progress" aria-hidden="true" />
      <article>
        <header className="wrap guide-head">
          <div>
            <Link to="guides/" className="back">
              <span aria-hidden="true">←</span> all guides
            </Link>
            <p className="pen">
              {guide.kicker} · {guide.minutes} minute read
            </p>
            <h1>{guide.title}</h1>
            <p className="lead">{guide.description}</p>
          </div>
          <div className="guide-cover reveal in">
            <Cover />
          </div>
        </header>

        <div className="wrap guide-body">
          <nav className="toc" aria-label="On this page">
            <p className="pen">on this page</p>
            <ol>
              {sections.map((section) => (
                <li key={section.id}>
                  <a href={`#${section.id}`} aria-current={current === section.id ? 'true' : undefined}>
                    {section.title}
                  </a>
                </li>
              ))}
            </ol>
          </nav>
          <div className="prose">
            {sections.map((section) => (
              <section key={section.id} id={section.id} aria-labelledby={`${section.id}-title`}>
                <h2 id={`${section.id}-title`}>{section.title}</h2>
                {section.body}
              </section>
            ))}
          </div>
        </div>
      </article>

      <section className="wrap next-guide" aria-label="Next guide">
        <p className="pen">{index + 1 < GUIDES.length ? 'read next' : 'back to the start'}</p>
        <GuideCard guide={next} wide />
      </section>

      <GetTheApp />
    </main>
  )
}

/** Guides end where the home page does: with the way to get the app. */
function GetTheApp() {
  return (
    <section className="wrap" aria-labelledby="get-app-title">
      <Reveal className="get-app">
        <h2 id="get-app-title">don't have it yet?</h2>
        <p>To-do for AI is free and open source, for Mac and Windows.</p>
        <Link to="#download" className="btn btn-primary">
          Get To-do for AI
        </Link>
      </Reveal>
    </section>
  )
}

/** The section being read: the last one whose heading has passed the top of the window. */
function useCurrentSection(sections: Section[]): string {
  const [current, setCurrent] = useState(sections[0].id)

  useEffect(() => {
    let frame = 0
    const find = () => {
      frame = 0
      let found = sections[0].id
      for (const section of sections) {
        const el = document.getElementById(section.id)
        if (el && el.getBoundingClientRect().top <= 160) found = section.id
      }
      setCurrent(found)
    }
    const onScroll = () => {
      if (!frame) frame = requestAnimationFrame(find)
    }
    find()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => {
      window.removeEventListener('scroll', onScroll)
      cancelAnimationFrame(frame)
    }
  }, [sections])

  return current
}
