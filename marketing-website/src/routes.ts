/**
 * The pages of the site besides the home page. Plain data with no imports,
 * because the build (vite.config.ts) reads it too: it writes one HTML file per
 * page, so every guide has its own address, title and social preview.
 */
export const SITE_URL = 'https://niranjangirhe.github.io/To-do-for-AI/'
export const HOME_TITLE = 'To-do for AI: the to-do list you share with your AI agents'
export const HOME_DESCRIPTION =
  'Plan something with Claude Code or Codex and save it as a to-do with the whole plan inside. Any agent can do the work later. Free and open source, for Mac and Windows.'

export type GuideMeta = {
  slug: string
  /** Shown as the page heading, in the site's lower-case voice. */
  title: string
  /** One sentence: what the reader can do after reading. */
  description: string
  /** A hand-written label above the title. */
  kicker: string
  minutes: number
}

/** In reading order: each guide ends with a link to the next. */
export const GUIDES: GuideMeta[] = [
  {
    slug: 'first-to-do',
    title: 'your first to-do in five minutes',
    description:
      'Install the app, save a plan from a chat, and start it in another agent. Everything you need to begin.',
    kicker: 'start here',
    minutes: 5,
  },
  {
    slug: 'good-to-dos',
    title: 'write to-dos an agent can finish',
    description:
      'What to save, when to save it and how to check it, so the next agent can start without asking you anything.',
    kicker: 'the best way to use it',
    minutes: 6,
  },
  {
    slug: 'handoffs',
    title: 'switch agents without starting over',
    description:
      'Out of usage, or the chat got too long? Hand the work to another agent, or to a fresh chat, and carry on.',
    kicker: 'when a chat runs out',
    minutes: 5,
  },
  {
    slug: 'get-more',
    title: 'get the most out of your list',
    description:
      'Nine small habits: let agents report back, ask what is waiting, use the shortcuts, and keep a record of why.',
    kicker: 'once you know the basics',
    minutes: 7,
  },
  {
    slug: 'online-list',
    title: 'one list on all your computers',
    description:
      'Keep your list in an online database you own, so your Mac and your Windows PC show the same to-dos.',
    kicker: 'for more than one computer',
    minutes: 4,
  },
]

export const GUIDES_TITLE = 'guides'
export const GUIDES_DESCRIPTION =
  'Short, practical guides to To-do for AI: how to start, how to write to-dos an agent can finish, and how to get the most out of your list.'

export const guidePath = (slug: string) => `guides/${slug}/`

export const findGuide = (slug: string) => GUIDES.find((guide) => guide.slug === slug)
