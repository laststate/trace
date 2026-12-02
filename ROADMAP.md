# Trace Roadmap

Vision and planned features for the Trace crash analytics platform.

## Current state

Trace is a self-hosted crash analytics backend that ingests LEP-encoded device
crashes via Relay, runs analysis pipelines, and exposes results through a web
UI and REST API. Core functionality is stable and production-ready.

**v0.8.0 milestone:** Several feature paths are DB-backed (Memorial Wall,
Postmortem, Anomaly Events, Chaos Results, Fleet Health, Public Crash API and
Device DNA). Mock preview mode and integration boundaries remain; this is not
a claim that every product surface is production-ready.

## Feature freeze (2026-11-30)

Until the **first paying customer**, work stays on the core only:
ingest → fingerprint → symbolication → UI, plus tenancy, auth and billing.
Everything else (multi-region, anomaly ML, Memorial/postmortem, soundboard,
new transports, extra queue backends) was moved to
[`ROADMAP-future.md`](ROADMAP-future.md). The active queue backend is
**Postgres only**; Redis/NATS/Cloudflare adapters are kept in code but are not
supported paths.

A gated strategy for expanding toward Sentry/Datadog-style workflows while
preserving Trace's embedded-systems focus is in
[`docs/COMPETITIVE-PARITY-ROADMAP.md`](docs/COMPETITIVE-PARITY-ROADMAP.md).
It does not override this feature freeze or create a release commitment.

## Near-term (next 3 months)

- [ ] **First Trace on real hardware** — board evidence + 90s video (the hero asset).
- [ ] **Symbolication quality** — file:line in the official slim container
  (a build-time image smoke check now verifies source locations; real
  hardware/toolchain qualification remains open; in-process DWARF is a later,
  demand-gated follow-up).
- [ ] **Support surface** — publish what is supported and the SLA per tier.
- [ ] **Design partners** — 3–5 fleets with a real, non-simulated workload.

## Completed features

- [x] Core crash ingestion and analysis
- [x] Symbolication (LLVM, addr2line)
- [x] Device DNA fingerprinting
- [x] Anomaly detection (DB-backed)
- [x] Fleet health scoring (DB-backed)
- [x] Web UI with React SPA
- [x] REST API with OpenAPI spec
- [x] OIDC SSO (PKCE, JWKS validation, membership-gated)
- [x] SAML SSO (goxmldsig signature verification + Conditions; IdP certificate required)
- [ ] Multi-provider billing (Stripe is implemented; Mercado Pago/Crypto require
  provider-specific production flows)
- [x] Helm charts for Kubernetes
- [x] Self-hosted deployment with Docker Compose
- [x] SDKs (JavaScript, Python)
- [x] Chaos engineering integration (DB-backed)
- [x] Soundboard for incident alerts
- [x] Memorial wall for device tributes (DB-backed)
- [x] All feature APIs now use real database queries

## Contributing

This roadmap is a living document. Suggestions and feedback are welcome via
[GitHub Issues](https://github.com/laststate/trace/issues) and
[GitHub Discussions](https://github.com/laststate/trace/discussions).
