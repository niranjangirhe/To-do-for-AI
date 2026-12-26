/**
 * The pages of the site besides the home page. Plain data with no imports,
 * because the build (vite.config.ts) reads it too: it writes one HTML file per
 * page, so every guide has its own address, title and social preview.
 */
export const SITE_URL = 'https://fetchup.dev/'
export const HOME_TITLE = 'Fetchup: a shared to-do list for Claude Code, Codex and you'
export const HOME_DESCRIPTION =
  'Save a plan from Claude Code or Codex as a to-do with its full context, and let any agent pick it up later. Free and open source, for Mac and Windows.'

export type GuideMeta = {
  slug: string
  /** Shown as the page heading, in the site's lower-case voice. */
  title: string
  /** One sentence: what the reader can do after reading. */
  description: string
  /** A hand-written label above the title. */
  kicker: string
  minutes: number
  /** For the browser tab, search results and shared links: words people search for. */
  searchTitle: string
  searchDescription: string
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
    searchTitle: 'Set up a to-do list for Claude Code and Codex',
    searchDescription:
      'Install Fetchup, save a plan from a Claude Code or Codex chat as a to-do, and start it in another agent. It takes about five minutes.',
  },
  {
    slug: 'good-to-dos',
    title: 'write to-dos an agent can finish',
    description:
      'What to save, when to save it and how to check it, so the next agent can start without asking you anything.',
    kicker: 'the best way to use it',
    minutes: 6,
    searchTitle: 'How to write tasks an AI agent can finish',
    searchDescription:
      'What context to save with a task, when to save it and how to check it, so the next AI agent can start without asking you anything.',
  },
  {
    slug: 'handoffs',
    title: 'switch agents without starting over',
    description:
      'Out of usage, or the chat got too long? Hand the work to another agent, or to a fresh chat, and carry on.',
    kicker: 'when a chat runs out',
    minutes: 5,
    searchTitle: 'Hand off work from one AI agent to another',
    searchDescription:
      'Out of usage, or the chat got too long? Hand the work with its context to another agent or a fresh chat, and carry on where you stopped.',
  },
  {
    slug: 'get-more',
    title: 'get the most out of your list',
    description:
      'Nine small habits: let agents report back, ask what is waiting, use the shortcuts, and keep a record of why.',
    kicker: 'once you know the basics',
    minutes: 7,
    searchTitle: "9 ways to get more from your AI agents' to-do list",
    searchDescription:
      'Nine small habits: let agents report back, ask what is waiting, use the shortcuts, and keep a record of why things were decided.',
  },
  {
    slug: 'online-list',
    title: 'one list on all your computers',
    description:
      'Keep your list in an online database you own, so your Mac and your Windows PC show the same to-dos.',
    kicker: 'for more than one computer',
    minutes: 4,
    searchTitle: 'Sync one to-do list between Mac and Windows',
    searchDescription:
      'Keep your list in an online database you own, so your Mac and your Windows PC, and the agents on them, share the same to-dos.',
  },
]

export const GUIDES_TITLE = 'Guides: plan and hand off work to AI agents'
export const GUIDES_DESCRIPTION =
  'Short guides to Fetchup: set up the list, write to-dos an AI agent can finish, and hand work from one agent to another.'

export const guidePath = (slug: string) => `guides/${slug}/`

export const findGuide = (slug: string) => GUIDES.find((guide) => guide.slug === slug)
