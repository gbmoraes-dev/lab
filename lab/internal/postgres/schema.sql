CREATE TABLE IF NOT EXISTS equipments (
    id                text PRIMARY KEY,
    interval          text NOT NULL,
    enabled           boolean NOT NULL DEFAULT false,
    status            text NOT NULL DEFAULT 'stopped',
    reason            text NOT NULL DEFAULT '',
    restarts          integer NOT NULL DEFAULT 0,
    revision          bigint NOT NULL DEFAULT 0,
    reported_revision bigint NOT NULL DEFAULT 0,
    reported_at       timestamptz
);
