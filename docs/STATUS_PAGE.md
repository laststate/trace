# Native status page

Trace serves a public status page from its own persisted component and incident
state. It does not require Gatus or another status-page provider. Gatus remains
an independent option for probing website, documentation, and TLS availability.

## Configure

All administration endpoints require a logged-in user with the `admin` role,
including local deployments, and use the selected project (`X-Project-ID` may
select a project the user can access).

1. Configure the page with `PUT /api/status/admin`:

   ```json
   { "slug": "service-status", "title": "Service status", "enabled": true }
   ```

2. Add a component with `POST /api/status/admin/components`:

   ```json
   {
     "name": "Trace ingestion",
     "group": "Core services",
     "status": "operational",
     "thresholds": {
       "durable_rate_degraded_below": 98,
       "durable_rate_down_below": 80,
       "queue_lag_degraded_seconds": 30,
       "queue_lag_down_seconds": 300,
       "crash_rate_degraded_above": 2,
       "crash_rate_down_above": 5
     }
   }
   ```

   Thresholds are optional; omitted or non-positive values use the defaults in
   `internal/statuspage`. The crash-rate thresholds are percentages of fatal
   events among the project's events during the preceding hour.

3. Use `PATCH /api/status/admin/components/{id}` with `{"status":"maintenance"}`
   to set a manual override. Use `{"clear_override":true}` to return control to
   telemetry derivation.
4. Open an incident with `POST /api/status/admin/incidents`, supplying
   `severity`, `title`, and `message`. To append a timeline update, supply the
   `incident_id`, `status`, and `message`.

The admin read endpoint is `GET /api/status/admin`.

## Public endpoints

- `GET /status/{slug}` renders the public HTML page.
- `GET /public/status/{slug}` returns its JSON projection.
- `GET /public/status/{slug}/feed.rss` returns the incident feed.
- `POST /public/status/{slug}/subscribe` accepts an email address as JSON or
  form data. The subscriber must confirm through the emailed link.
- The confirmation and unsubscribe links require a subsequent form POST so
  link-preview scanners cannot activate them by fetching a GET link.

Public reads are rate-limited per IP and use short public cache lifetimes.
Administration routes require authentication; the public projection omits
internal thresholds, manual-override metadata, subscriber details, and event
evidence.

Status derivation runs through idempotently scheduled worker jobs. It considers
event durability, queue lag, fatal-event percentage, and database readiness;
manual component overrides take precedence. The displayed 30-day percentage is
based on recorded critical-incident durations and is shown only when health
telemetry exists in the window; it is not an external synthetic probe.

Status updates are queued transactionally with incident timeline changes.
Enabled notification channels can opt into announcements using
`status_announcements: true`; verified email subscribers receive the same
updates. Email subscription confirmation requires configured SMTP.
