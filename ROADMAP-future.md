# Trace — features frozen until the first paying customer

**Decision 2026-11-30.** These features exist or were planned, but are
**outside the active roadmap**. They get no new work, no new backends, and no
support documentation until there is a first paying customer and the
support surface fits one person.

| Feature | Current state | Reason for freeze |
|---------|---------------|-------------------|
| Multi-region / replication | planned (control-plane only) | No replication backend; high operating cost |
| Anomaly detection "ML" | DB-backed, ML pending | No real customer signal; risk of an empty feature |
| Fleet digital twin | planned | Speculative |
| AI-powered postmortems / Memorial wall | DB-backed / template | Not the sales wedge |
| Incident soundboard | implemented | Distraction from the core |
| Custom dashboards (drag-and-drop) | planned | Large UI surface |
| WebSocket real-time streaming | planned | Doesn't block the MVP |
| Redis / NATS / Cloudflare queues | implemented | **Postgres only** as the active backend |
| New transports | planned | No customer has asked |
| API v2 / GraphQL | planned | API v1 serves the pilot |
| Compliance reporting (SOC2/ISO) | planned | Depends on a real compliance program |
| Cross-project analytics | DB-backed | Secondary |

## Re-entry criteria

A feature returns to the active roadmap when a **named paying customer**
asks for it, with evidence that the core (ingest → fingerprint → symbolication → UI,
tenancy, auth, billing) is already stable. Record the customer and the evidence in this
file before reopening.

See also `laststate/docs/POSITIONING.md` (SKU tree) and the internal ledger `O4`.
