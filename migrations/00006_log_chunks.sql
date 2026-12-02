-- +goose Up
CREATE TABLE log_chunks (
    attempt_id uuid NOT NULL REFERENCES job_attempts (id),
    sequence bigint NOT NULL,
    byte_offset bigint NOT NULL,
    payload bytea NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (attempt_id, sequence),
    CONSTRAINT log_chunks_sequence_check CHECK (sequence > 0),
    CONSTRAINT log_chunks_size_check CHECK (octet_length(payload) BETWEEN 1 AND 65536)
);

-- +goose Down
DROP TABLE IF EXISTS log_chunks;
