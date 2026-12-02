CREATE TABLE IF NOT EXISTS status_pages (
    project_id UUID PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    slug TEXT NOT NULL UNIQUE,
    enabled BOOLEAN NOT NULL DEFAULT false,
    title TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS status_components (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    component_group TEXT NOT NULL DEFAULT 'Services',
    current_status TEXT NOT NULL DEFAULT 'operational'
        CHECK (current_status IN ('operational','degraded','down','maintenance')),
    manual_status TEXT
        CHECK (manual_status IS NULL OR manual_status IN ('operational','degraded','down','maintenance')),
    thresholds JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(project_id, name)
);
CREATE INDEX IF NOT EXISTS status_components_project_idx ON status_components(project_id, component_group, name);

CREATE TABLE IF NOT EXISTS status_incidents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    component_id UUID REFERENCES status_components(id) ON DELETE SET NULL,
    fingerprint TEXT NOT NULL DEFAULT '',
    severity TEXT NOT NULL DEFAULT 'warning'
        CHECK (severity IN ('info','warning','error','fatal')),
    title TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'investigating'
        CHECK (status IN ('investigating','identified','monitoring','resolved')),
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS status_incidents_active_fingerprint_idx
    ON status_incidents(project_id, fingerprint) WHERE resolved_at IS NULL AND fingerprint <> '';
CREATE INDEX IF NOT EXISTS status_incidents_project_started_idx
    ON status_incidents(project_id, started_at DESC);

CREATE TABLE IF NOT EXISTS status_incident_updates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    incident_id UUID NOT NULL REFERENCES status_incidents(id) ON DELETE CASCADE,
    status TEXT NOT NULL
        CHECK (status IN ('investigating','identified','monitoring','resolved')),
    message TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS status_incident_updates_incident_idx
    ON status_incident_updates(incident_id, created_at DESC);

CREATE TABLE IF NOT EXISTS status_subscribers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    verification_token_hash TEXT NOT NULL DEFAULT '',
    unsubscribe_token_hash TEXT NOT NULL DEFAULT '',
    verified_at TIMESTAMPTZ,
    verification_expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(project_id, email)
);

CREATE TABLE IF NOT EXISTS status_subscriber_deliveries (
    subscriber_id UUID NOT NULL REFERENCES status_subscribers(id) ON DELETE CASCADE,
    update_id UUID NOT NULL REFERENCES status_incident_updates(id) ON DELETE CASCADE,
    delivered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(subscriber_id, update_id)
);

CREATE TABLE IF NOT EXISTS worker_schedule_runs (
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task TEXT NOT NULL,
    schedule_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(project_id, task, schedule_key)
);

CREATE TABLE IF NOT EXISTS scheduled_delivery_runs (
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task TEXT NOT NULL,
    schedule_key TEXT NOT NULL,
    channel_id UUID NOT NULL REFERENCES notification_channels(id) ON DELETE CASCADE,
    delivered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(project_id, task, schedule_key, channel_id)
);
