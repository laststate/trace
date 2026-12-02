CREATE UNIQUE INDEX IF NOT EXISTS pr_records_id_project_unique
    ON pr_records(id, project_id);
CREATE UNIQUE INDEX IF NOT EXISTS releases_id_project_unique
    ON releases(id, project_id);

CREATE TABLE IF NOT EXISTS pr_release_links (
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    pr_record_id UUID NOT NULL,
    release_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(pr_record_id, release_id),
    FOREIGN KEY(pr_record_id, project_id) REFERENCES pr_records(id, project_id) ON DELETE CASCADE,
    FOREIGN KEY(release_id, project_id) REFERENCES releases(id, project_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS pr_release_links_release_idx ON pr_release_links(project_id, release_id);
