CREATE INDEX IF NOT EXISTS jobs_active_process_event_idx
    ON jobs ((payload->>'event_id'))
    WHERE type = 'process_event'
      AND status IN ('ready', 'retry', 'leased');
