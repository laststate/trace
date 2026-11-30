# Open vs Commercial (Trace editions)

Status: **design decision, not yet enforced in code**. This page is the
authoritative description of the three editions and the boundary the license
gate must implement (internal item `O5`). Until the gate ships, `local` mode
must not be described as a free enterprise edition.

| Capability | CE (AGPL-3.0) | EE self-host (paid) | Cloud (managed) |
|------------|---------------|---------------------|-----------------|
| Ingest, fingerprint, symbolication, core UI | ✅ | ✅ | ✅ |
| Single tenant | ✅ | ✅ | — |
| Multi-tenant | — | ✅ | ✅ |
| Auth (local users, bearer scopes) | ✅ | ✅ | ✅ |
| OIDC / SAML / MFA | — | ✅ | ✅ |
| Audit log | — | ✅ | ✅ |
| Retention policy | — | ✅ | ✅ |
| Ingest quotas | — | ✅ | ✅ |
| Support SLA | community | contract | contract |

## Why the boundary is drawn here

- `local` deployment mode currently returns an "everything unlocked" tier. That
  makes enterprise features free forever on AGPL code and removes the reason to
  buy EE — the open-core fence leaks. The gate moves those features behind a
  license check so self-hosting CE stays genuinely free and self-hosting EE is
  a paid contract.
- Shipping SSO/SAML/OIDC in the AGPL repository is fine as source; **using** them
  without a license in a multi-tenant or internet-facing deployment is what the
  commercial edition controls. This avoids the AGPL §13 network-use obligation
  for closed deployments without relicensing CE.
- The funnel (Latch, Relay, LEP, CLI, Simulator) stays Apache-2.0 and free
  forever. See `laststate/docs/POSITIONING.md`.

## Gate design (to implement)

1. Add a `TRACE_LICENSE_KEY` input and a small offline verifier (signed,
   edition + expiry + tenant count) in a new internal package. No phone-home
   requirement; verify locally so air-gapped EE works.
2. Gate at **startup + middleware**, not per request: when edition is `ee` and
   the license is missing/invalid, refuse to start or fall back to CE with a
   clear log. Never silently downgrade an EE customer's auth config.
3. Feature list gated by the license claim: SSO/SAML/MFA, audit log, retention,
   quotas, multi-tenant. Core ingest/fingerprint/symbolication/UI stay ungated.
4. Keep `local` mode as the CE developer/single-tenant mode. Remove the
   "everything unlocked" tier from `local` once the gate lands; until then,
   document it as development-only.
5. Add tests for: valid EE key, expired key, wrong edition, missing key in EE,
   and CE with no key (must still boot).
6. Add a CHANGELOG entry and update `README.md` deployment-mode table in the
   same change.

## Open questions for the maintainer

- License format and signing key custody (who holds the private key).
- Whether offline verification needs hardware binding (likely not for v1).
- Whether existing pilot deployments get a grace period before the gate is
  enforced.

Until these are answered, **do not enable the gate in `main`** — it would be a
breaking change for pilots.
