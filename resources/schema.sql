CREATE TABLE IF NOT EXISTS file_metadata (
    id                 BIGSERIAL PRIMARY KEY,
    original_file_name TEXT        NOT NULL,
    stored_file_name   TEXT        NOT NULL UNIQUE,
    file_size          BIGINT      NOT NULL,
    mime_type          TEXT        NOT NULL,
    upload_date        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);