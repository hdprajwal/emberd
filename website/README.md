# emberd website

The documentation and landing site for **emberd**, the Firecracker microVM
sandboxing runtime. Built with [Next.js](https://nextjs.org) (App Router) and
[Fumadocs](https://fumadocs.dev); content is MDX.

## Stack

- Next.js 16 + React 19
- Fumadocs (`fumadocs-ui`, `fumadocs-core`, `fumadocs-mdx`)
- Tailwind CSS v4
- Fonts: Schibsted Grotesk (landing, docs headings), Inter (docs body), JetBrains Mono (code)
- Theme follows the OS by default; the docs toggle overrides it, and the landing follows that choice

## Develop

```bash
pnpm install
pnpm dev          # http://localhost:3000
```

```bash
pnpm build        # production build
pnpm start        # serve the build
pnpm types:check  # fumadocs-mdx + next typegen + tsc --noEmit
```

## Structure

| Path | What it is |
| --- | --- |
| `app/(home)/page.tsx` | Custom landing page. Not the Fumadocs `HomeLayout`. |
| `app/(home)/layout.tsx` | Landing shell: the `.paper-landing` scope. |
| `components/isolation-scene.tsx` | The landing's hero drawing: sandboxes as stacks of plates on one host. |
| `components/diagrams.tsx` | The docs diagrams, used in MDX as `<Diagram name="…" alt="…" />`. |
| `app/docs/layout.tsx` | Fumadocs `DocsLayout` plus the pre-alpha `Banner`. |
| `app/layout.tsx` | Root layout: fonts, default page title, `RootProvider` (theme). |
| `app/global.css` | Tailwind + Fumadocs preset, docs accent and diagram colors, and all landing styles scoped under `.paper-landing`. |
| `content/docs/*.mdx` | The documentation pages. |
| `content/docs/meta.json` | Sidebar order and grouping. |
| `lib/source.ts` | Fumadocs content source adapter. |
| `lib/layout.shared.tsx` | Shared layout options (nav title/logo, GitHub URL). |
| `lib/shared.ts` | App name, routes, git config constants. |
| `app/api/search/route.ts` | Search route handler. |
| `public/`, `app/icon.svg` | Static assets, logo, and favicon. |

## Editing the docs

Add or edit `.mdx` files under `content/docs/`. Frontmatter (`title`,
`description`) drives the page head; `meta.json` controls sidebar order. Fumadocs
components like `<Callout>`, `<Cards>`, and `<Banner>` are available in MDX. The
MDX/frontmatter schema lives in `source.config.ts`.

## Landing page

Ink on paper with one ember surface, in light and dark. Every landing style is
scoped under `.paper-landing` in `app/global.css`, where `.dark` only swaps the
color tokens, so nothing leaks into the docs theme.

The performance figures on the page are copied from
`content/docs/performance.mdx`. Update both when the benchmark is re-run.

## Logo & favicon

The brand marks live in the repo-root `assets/` directory (source of truth). The
site uses copies:

- `components/logo.tsx` — nav/header mark; its upper bars take the text color so it works in both themes
- `public/logo.svg` — the static dark-surface version
- `app/icon.svg` — browser-tab favicon (the ember tile)

To swap the mark, copy a different file from `assets/` over the two SVGs and
update the paths in `components/logo.tsx`.

## Pre-alpha banner

`app/docs/layout.tsx` renders a dismissible Fumadocs `Banner` warning that the
project is pre-alpha and may have breaking changes. Bump the banner's `id` when
you reword it so previously-dismissed visitors see the new message.
