# Product — Trace web UI

Trace is the web surface of LastState's embedded crash-evidence pipeline. Latch captures on-device, LEP carries the record, Relay stores it durably, and Trace turns it into an issue a firmware engineer can act on. The UI is used daily by firmware and reliability leads who need verifiable evidence, not generic observability.

## Audience and scene

- **Daily user:** firmware/reliability engineer investigating HardFaults, watchdog resets, OOM and stack overflows across device fleets.
- **Scene:** desktop at a workbench or on-call; the dashboard is read at a glance and drilled into under pressure.
- **Buyer:** lead who needs vendor-neutral, self-hostable evidence; Trace Cloud and Trace EE are the commercial editions, Trace CE is self-hosted.

## Product truth (unchanged by the redesign)

- Ingest → fingerprint → symbolication → issue groups, with stack frames, breadcrumbs and device context.
- Pipelines: `issue`, `health`, `log`, `metric`, `boot`.
- Real-time updates via `/api/stream` (SSE) with polling fallback.
- Auth, RBAC, OIDC/SAML, quotas, billing and audit are product features, not UI decoration.

## Constraints

- Feature freeze (2026-11-30): the UI redesign does not add custom drag-and-drop dashboards, WebSocket, browser session replay, latency or cost panels. None of these exist in the backend.
- Prometheus and Grafana are already active in the stack and remain the system-of-record for infrastructure metrics; the UI surfaces only what its own endpoints provide.
- Self-hosted deployments may have no consent backend and no Sentry DSN. Optional telemetry must stay inert in that case.

## Brand commitments

- Visual world is pinned to the approved marketing site (`website/`): black surfaces, 1px `#292929` lines, zero radius, Inter + JetBrains Mono, blue `#2f6bff`, lime `#e6ff5c`.
- Voice is terse and evidence-led: "verifiable", "durable ACK", "breadcrumbs", "fingerprint". Never "generic observability".
- Sentry is telemetry **of the app**, never an ingestion source for device crashes.
