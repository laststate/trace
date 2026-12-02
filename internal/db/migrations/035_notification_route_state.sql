ALTER TABLE notification_routes
    ADD COLUMN IF NOT EXISTS quiet_hours JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE TABLE IF NOT EXISTS notification_route_state (
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    issue_id UUID NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    last_fired JSONB NOT NULL DEFAULT '{}'::jsonb,
    first_seen JSONB NOT NULL DEFAULT '{}'::jsonb,
    acked JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(project_id, issue_id)
);
