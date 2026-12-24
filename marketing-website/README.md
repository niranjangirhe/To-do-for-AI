# To-do for AI: marketing website

The public website for To-do for AI. Built with React, TypeScript and Vite.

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

- `src/App.tsx`: page sections (hero, why, free and open source, what you can do with it, what's in a to-do, the app, one list on all your computers, questions, download)
- `src/HeroPicture.tsx`: the animated picture in the hero (one agent, your list, another agent). It loops, and stays still on the finished picture when the visitor asks for reduced motion
- `src/Anatomy.tsx`: annotated to-do card diagram
- `src/release.ts`: release version and download URLs (version read from `public/appcast.xml` at build time in `vite.config.ts`)
- `src/index.css`: styles
- `index.html`: page title and Open Graph / Twitter social preview metadata
- `public/screenshots/`: compressed WebP screenshots of the app (captured from an isolated `TODO_FOR_AI_HOME` local list with invented example to-dos)
- `public/og-image.png`: 1200×630 social preview image
- `public/appcast.xml`: Mac update feed, written by the release workflow: do not edit by hand
- `public/favicon.svg`: logo / favicon

The release workflow updates `public/appcast.xml` and redeploys the site on each new release, so the download buttons follow the latest version automatically.
