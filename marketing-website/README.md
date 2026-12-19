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

The build is a static site, so `dist/` can be deployed to any static host.

## Deploy (GitHub Pages)

`.github/workflows/deploy-website.yml` builds and deploys the site on every push to `main` that changes `marketing-website/`, and can also be run by hand from the Actions tab.

- GitHub Pages serves the site at `https://<owner>.github.io/<repo>/`, so the workflow builds with `BASE_PATH=/<repo>/`. Locally the base stays `/`.
- One-time setup: in the repository, go to **Settings → Pages** and set **Source** to **GitHub Actions**.
- With a custom domain, set `BASE_PATH=/` in the workflow.

## Structure

- `src/App.tsx`: all page sections (hero, problem, how it works, use cases, handoffs, open source, roadmap)
- `src/index.css`: styles
- `index.html`: page title and social preview metadata
- `public/favicon.svg`: logo / favicon

Content follows the decisions in [`docs/`](../docs). Keep the roadmap section in sync with `docs/PLAN.md` and `docs/DESIGN.md`.
