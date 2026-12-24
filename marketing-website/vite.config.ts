import { readFileSync } from 'node:fs'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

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

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  define: {
    __APP_VERSION__: JSON.stringify(appVersion),
  },
  // GitHub Pages serves the site from /<repo>/, so the deploy workflow sets
  // BASE_PATH=/To-do-for-AI/. Locally it stays at the root.
  base: process.env.BASE_PATH ?? '/',
})
