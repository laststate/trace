-- CODEOWNERS-style ownership + runbook per fingerprint.
CREATE TABLE IF NOT EXISTS fingerprint_runbooks (
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    fingerprint TEXT NOT NULL,   -- exact fingerprint or trailing '*' prefix glob, '*' = catch-all
    owner TEXT NOT NULL DEFAULT '',
    runbook_url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, fingerprint)
);
