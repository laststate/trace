# Trace web UI

React dashboard for Trace. The visual system mirrors the approved `website/`: see `../docs/DESIGN.md` and `../docs/PRODUCT.md`.

## Stack

React 19.3.1, react-dom 19.3.1, react-router-dom 7.18.7, Vite 8.4.0, `@vitejs/plugin-react` 6.3.0, plain CSS (`tokens.css` → `styles.css` → `skin.css`), TypeScript, Radix UI, lucide-react. No Tailwind, no chart library.

Requires Node 20.19+ / 22.12+ (Vite 8). If npm reports a peer conflict from an old lockfile, install with `npm install --legacy-peer-deps`.

## Development

```bash
npm install
npm run dev
npm test          # unit tests
npm run test:e2e  # Playwright (npx playwright install chromium once)
npm run build     # type-check, build, and enforce the initial JS gzip budget
```

Overview keeps a Summary, Issues, Events, and Fleet tab. Summary starts with issue triage; the other tabs expose the API-backed trends, severity, pipeline, and architecture charts.

The dev server proxies `/api`, `/v1`, `/metrics`, `/health` and `/openapi.json` to `http://localhost:8080`. `TRACE_MOCK=true go run ./cmd/trace` from `../` gives a backend without a database.

## Environment

All optional scripts are owned by c15t (`src/consent.tsx`). Leave a value empty to disable that vendor.

| Variable | Purpose |
|---|---|
| `VITE_C15T_BACKEND_URL` | Consent backend. Without it, production loads no optional scripts; development uses local mode. |
| `VITE_SENTRY_DSN` | Sentry DSN. With no DSN, no Sentry helper is registered. |
| `VITE_UMAMI_WEBSITE_ID` | Umami site ID. |
| `VITE_UMAMI_SCRIPT_URL` | Self-hosted Umami script URL. |
| `VITE_UMAMI_HOST_URL` | Self-hosted Umami event host. |
| `VITE_SITE_URL` | Public site URL, used for the "Website ↗" link and the Sentry release label. Defaults to `https://laststate.io`. |

Sentry uses the c15t `sentry()` helper with `loadMode: 'after-consent'` and no Replay. `src/lib/telemetry.ts` scrubs device identifiers, firmware versions, credentials and URL query strings before capture. Self-hosted installations stay inert without a DSN or consent backend.

## Charts

`src/charts.tsx` holds all chart primitives. They render only the series they receive — no zero-padding and no fallback sample arrays. An empty series renders an explicit empty state. CSV export uses the same real series.

## Visual verification

`node scripts/preview-shot.mjs` captures Overview and issue-detail with a mocked API (requires `npm run serve:dist` on :4173). `node scripts/verify-visual.mjs` checks tooltip hover and desktop/mobile overflow.
