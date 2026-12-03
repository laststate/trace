-- Persisted anomaly thresholds shared across API/worker restarts.
CREATE TABLE IF NOT EXISTS anomaly_thresholds (
    metric      TEXT PRIMARY KEY,
    min_value   DOUBLE PRECISION NOT NULL DEFAULT 0,
    max_value   DOUBLE PRECISION NOT NULL DEFAULT 0,
    enabled     BOOLEAN NOT NULL DEFAULT true,
    alert_once  BOOLEAN NOT NULL DEFAULT false,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
