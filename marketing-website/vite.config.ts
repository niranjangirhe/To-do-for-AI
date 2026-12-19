import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  // GitHub Pages serves the site from /<repo>/, so the deploy workflow sets
  // BASE_PATH=/To-do-for-AI/. Locally it stays at the root.
  base: process.env.BASE_PATH ?? '/',
})
