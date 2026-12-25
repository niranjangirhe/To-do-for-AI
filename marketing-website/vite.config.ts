import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import react from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite'
import {
  GUIDES,
  GUIDES_DESCRIPTION,
  HOME_DESCRIPTION,
  HOME_TITLE,
  SITE_URL,
  guidePath,
} from './src/routes.ts'

function readReleaseVersion(): string {
  const xml = readFileSync(new URL('./public/appcast.xml', import.meta.url), 'utf8')
  const match = xml.match(/<sparkle:shortVersionString>([^<]+)<\/sparkle:shortVersionString>/)
  const version = match?.[1]?.trim()
  if (!version) {
    throw new Error('Could not read <sparkle:shortVersionString> from public/appcast.xml')
  }
  return version
}

const appVersion = readReleaseVersion()

const escapeHtml = (text: string) =>
  text.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

/** Replaces every occurrence, and fails the build if there was nothing to replace. */
function swap(html: string, from: string, to: string): string {
  if (!html.includes(from)) throw new Error(`index.html no longer contains: ${from}`)
  return html.replaceAll(from, to)
}

/**
 * The site is one app, but GitHub Pages serves files. So after the build this
 * writes a copy of index.html for every page (guides/…/index.html) with that
 * page's own title, description and address, a 404.html for anything else, and
 * a sitemap.
 */
function pages(): Plugin {
  let outDir = ''
  return {
    name: 'todo-for-ai-pages',
    apply: 'build',
    configResolved(config) {
      outDir = resolve(config.root, config.build.outDir)
    },
    closeBundle() {
      const home = readFileSync(resolve(outDir, 'index.html'), 'utf8')
      const write = (path: string, title: string, description: string) => {
        let html = swap(home, escapeHtml(HOME_TITLE), escapeHtml(title))
        html = swap(html, escapeHtml(HOME_DESCRIPTION), escapeHtml(description))
        html = swap(html, `"${SITE_URL}"`, `"${SITE_URL}${path}"`)
        const file = resolve(outDir, path.endsWith('/') ? `${path}index.html` : path)
        mkdirSync(dirname(file), { recursive: true })
        writeFileSync(file, html)
      }

      write('guides/', `Guides · To-do for AI`, GUIDES_DESCRIPTION)
      for (const guide of GUIDES) {
        const title = guide.title[0].toUpperCase() + guide.title.slice(1)
        write(guidePath(guide.slug), `${title} · To-do for AI`, guide.description)
      }
      write('404.html', 'Page not found · To-do for AI', HOME_DESCRIPTION)
      const lost = resolve(outDir, '404.html')
      writeFileSync(
        lost,
        swap(readFileSync(lost, 'utf8'), '<title>', '<meta name="robots" content="noindex" />\n    <title>'),
      )

      const urls = ['', 'guides/', ...GUIDES.map((guide) => guidePath(guide.slug))]
      writeFileSync(
        resolve(outDir, 'sitemap.xml'),
        `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls
          .map((path) => `  <url><loc>${SITE_URL}${path}</loc></url>`)
          .join('\n')}\n</urlset>\n`,
      )
    },
  }
}

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), pages()],
  define: {
    __APP_VERSION__: JSON.stringify(appVersion),
  },
  // The site is at the root of fetchup.dev, and locally too. Without a custom
  // domain GitHub Pages serves it from /<repo>/, and the deploy workflow sets
  // BASE_PATH to whichever is in use.
  base: process.env.BASE_PATH ?? '/',
})
