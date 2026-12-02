-- ChatOps actions need ack/silence state on the issue itself.
ALTER TABLE issues ADD COLUMN IF NOT EXISTS acknowledged_at TIMESTAMPTZ;
ALTER TABLE issues ADD COLUMN IF NOT EXISTS acknowledged_by UUID REFERENCES users(id);
ALTER TABLE issues ADD COLUMN IF NOT EXISTS silenced_until TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS issues_silenced_until_idx ON issues(silenced_until) WHERE silenced_until IS NOT NULL;
