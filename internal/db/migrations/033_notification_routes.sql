-- Persisted routing rules so the worker can load per-project notify.ResolveRoutes.
CREATE TABLE IF NOT EXISTS notification_routes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    match_severities TEXT[] NOT NULL DEFAULT '{}',
    match_types TEXT[] NOT NULL DEFAULT '{}',
    match_device_groups TEXT[] NOT NULL DEFAULT '{}',
    match_releases TEXT[] NOT NULL DEFAULT '{}',
    channel TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    cooldown_seconds INT NOT NULL DEFAULT 0,
    escalate_after_seconds INT NOT NULL DEFAULT 0,
    escalate_channel TEXT NOT NULL DEFAULT '',
    escalate_target TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS notification_routes_project_idx ON notification_routes(project_id) WHERE enabled;
