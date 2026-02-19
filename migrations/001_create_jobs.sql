-- Create jobs table
CREATE TABLE IF NOT EXISTS jobs (
    id          VARCHAR(36) PRIMARY KEY,
    payload     JSONB       NOT NULL,
    status      VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    retry_count INTEGER     NOT NULL DEFAULT 0,
    max_retry   INTEGER     NOT NULL DEFAULT 3,
    trace_id    VARCHAR(36) NOT NULL,
    error       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for status-based queries
CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs (status);

-- Index for trace_id lookups
CREATE INDEX IF NOT EXISTS idx_jobs_trace_id ON jobs (trace_id);

-- Index for ordering by creation time
CREATE INDEX IF NOT EXISTS idx_jobs_created_at ON jobs (created_at DESC);
