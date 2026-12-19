# To-do for AI: marketing website

The public "coming soon" site for To-do for AI. Built with React, TypeScript and Vite.

## Run locally

```bash
npm install
npm run dev
```

## Build

```bash
npm run build     # outputs static files to dist/
npm run preview   # serves the built site locally
```

The build is a static site, so `dist/` can be deployed to any static host (GitHub Pages, Netlify, Vercel, Cloudflare Pages, ...).

## Structure

- `src/App.tsx`: all page sections (hero, problem, how it works, use cases, handoffs, open source, roadmap)
- `src/index.css`: styles
- `index.html`: page title and social preview metadata
- `public/favicon.svg`: logo / favicon

Content follows the decisions in [`docs/`](../docs). Keep the roadmap section in sync with `docs/PLAN.md` and `docs/DESIGN.md`.
