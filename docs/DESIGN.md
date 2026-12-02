# Design — Trace web UI

Surface: Operate (dashboard). Path: code-led. World: dark/roxo with modern shadcn-like controls, retaining the LastState black canvas + 1px lines. Re-pinned by the partner after first renders; no direction tournament. Canonical implementation: `trace/web/src/`.

## Tokens

Source of truth: `trace/web/src/tokens.css`; the LastState layer is `trace/web/src/skin.css`, loaded after the legacy `styles.css`.

| Role | Value |
|---|---|
| Canvas / surfaces | `#000`, `#080808`, `#0f0f0f`, `#141414` |
| Lines | `#292929` (primary), `#1b1b1b` (soft), always 1px |
| Text | `#fff`, `#9b9b9b` (muted), `#8a8a8a` (dim) |
| Accent | purple `#8b5cf6`, hover `#7c3aed`, soft `#a78bfa`, ring `rgba(139,92,246,.45)`; `#e6ff5c` highlight |
| State | `#5aa982` (ok), `#d3a546` (warn), `#e06a5a` (fatal) |
| Type | Inter 400/500/600, JetBrains Mono 400/500 |
| Radius | 8px controls, 12px cards, pills for badges; shadow-sm/md |
| Motion | `cubic-bezier(.23,1,.32,1)`, 160ms controls / 240ms entrances, `scale(.97)` on press |

## Composition

- **Shell:** 224px sidebar on `#080808`; sticky 56px dark topbar (`rgba(10,10,12,.92)`, blur, 1px line); scrollable content capped at `--wrap: 1360px`.
- **Navigation:** 10 primary items, remaining routes under `More`, grouped by the existing section labels. Marketing pages (Docs/Blog/FAQ/Pricing) link out to the website.
- **Hierarchy:** Summary starts with a compact KPI strip and prioritized issue feed. Overview tabs retain the deeper issue, event, and fleet analytics: first-seen/status/severity (7d), volume/pipeline, event volume by reported architecture (14d), and device impact.
- **Labels:** mono 9–10px uppercase with `letter-spacing:.09em`; numerals in tabular data use the mono face.

## Charts

- Primitives live in `src/charts.tsx`, pure SVG, no chart library.
- **No fabricated data:** no zero-padding, no literal fallback arrays. Empty series render "No data in this window" with the active window and filters.
- Chart selection: bars for discrete time buckets; lines for continuous series; small multiples with a shared scale instead of overlapping areas; donut only for parts of a whole; ranked horizontal bars for categories; histogram for distributions.
- Every chart has a unit, a time window, a textual legend, `role="img"` + `aria-label`, and a pointer tooltip with label/value/unit/timestamp. Gradient IDs are stable (`useId`).
- Palette for series (max 5, then "other"): `#8b5cf6`, `#e6ff5c`, `#2f6bff`, `#22d3ee`, `#9b9b9b`. Semantic colours are reserved for state.
- CSV export uses the real series only.

## Motion and accessibility

- One entrance signature: opacity + 8px translate, 240ms ease-out, 40ms stagger. Keyboard-initiated actions (Ctrl+K, `/`, `?`) have no animation.
- `prefers-reduced-motion` keeps opacity/colour only. Focus rings, caret, selection and scrollbars are themed from the palette.
- Contrast target: body/placeholder ≥4.5:1, large text ≥3:1.

## Telemetry

- `src/consent.tsx` is the only owner of optional scripts. `@sentry/react` is initialised through the c15t `sentry()` helper with `loadMode: 'after-consent'`; no DSN means no script.
- `src/lib/telemetry.ts` is the only coupling point. `scrubContext` removes device IDs, fingerprints, firmware versions, credentials and URL query strings before any capture, and is unit-tested.
- Sentry never receives device/Lep payloads — that data belongs to Trace, the product.
