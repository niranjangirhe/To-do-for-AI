# Fetchup: marketing website

The public website for Fetchup. Built with React, TypeScript and Vite.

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

- The site's address is <https://fetchup.dev/>, also written in `SITE_URL` (`src/routes.ts`) and `index.html`. The domain is set in **Settings → Pages → Custom domain**; a `CNAME` file is not used with this kind of deploy.
- The workflow asks GitHub Pages for the site's base path and builds with it: `/` on the custom domain, `/<repo>/` without one. After changing the domain, run the workflow again.
- The repository was called `To-do-for-AI` until 2026-12-27. GitHub forwards its old address, so releases up to 0.6.1 find their updates: never make a new repository with that name. The old site address, `https://niranjangirhe.github.io/To-do-for-AI/`, is only read by Mac apps up to 0.5.0 and may stop working.
- One-time setup: in the repository, go to **Settings → Pages** and set **Source** to **GitHub Actions**.

## Pages

The site is one React app with a few pages: the home page, `guides/`, and one page per guide (`guides/<slug>/`). GitHub Pages serves files, so the build writes a copy of `index.html` for each page with that page's own title, description and address, plus `404.html` and `sitemap.xml` (see `pages()` in `vite.config.ts`). Links between pages don't reload the site (`src/router.ts`, `src/Link.tsx`).

To add a guide: add it to `GUIDES` in `src/routes.ts`, write its sections in `src/guides/<slug>.tsx`, and give it a drawing and its sections in `src/Guides.tsx`.

## Structure

- `src/App.tsx`: picks the page, and holds the header (sticky, with the theme switch) and the footer
- `src/Home.tsx`: the home page's sections (hero, why, free and open source, what you can do with it, what's in a to-do, the app, one list on all your computers, up and running in five minutes, guides, questions, download)
- `src/Guides.tsx`: the list of guides and the page a guide is shown on (contents on the side, reading progress, next guide)
- `src/guides/`: the guides' text, one file each, and `parts.tsx` with the pieces they are written with (prompts with a copy button, chats, steps, tips, screenshots)
- `src/routes.ts`: the pages' titles and descriptions, read by the app and by the build
- `src/Art.tsx`: the drawings (the three steps, the guides' covers). One style: ink outlines, green for what the app adds, dotted arrows, pen notes
- `src/Reveal.tsx`: lets content rise into place the first time it scrolls into view. It does nothing when the visitor asks for reduced motion
- `src/Theme.tsx`: the light and dark theme switch. The page follows the system until the visitor chooses, and `index.html` sets the theme before anything is drawn
- `src/HeroPicture.tsx`: the animated picture in the hero (one agent, your list, another agent). It loops, and stays still on the finished picture when the visitor asks for reduced motion
- `src/Anatomy.tsx`: annotated to-do card diagram
- `src/release.ts`: release version and download URLs (version read from `public/appcast.xml` at build time in `vite.config.ts`)
- `src/index.css`: styles. Colours are variables at the top, once for the light page and once for the dark one
- `index.html`: page title and Open Graph / Twitter social preview metadata for the home page
- `public/screenshots/`: compressed WebP screenshots of the app (captured from an isolated `FETCHUP_HOME` local list with invented example to-dos)
- `public/og-image.png`: 1200×630 social preview image
- `public/appcast.xml`: Mac update feed, written by the release workflow: do not edit by hand
- `public/favicon.svg`: logo / favicon

The release workflow updates `public/appcast.xml` and redeploys the site on each new release, so the download buttons follow the latest version automatically.
