-- Keys of the exchange websites to the site API (siteapi), issued and revoked
-- in the console (поручение пользователя 07.12.2026). Only the SHA-256 of a
-- key is kept; the key itself is shown once, when it is issued.
CREATE TABLE site_keys (
    id          uuid PRIMARY KEY,
    name        text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    description text NOT NULL DEFAULT '',
    key_prefix  text NOT NULL,
    key_hash    bytea NOT NULL UNIQUE CHECK (length(key_hash) = 32),
    status      text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'REVOKED')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL DEFAULT '',
    revoked_at  timestamptz,
    revoked_by  text
);

-- Two active keys of one site name would not tell the sites apart in the log.
CREATE UNIQUE INDEX site_keys_active_name ON site_keys (lower(btrim(name))) WHERE status = 'ACTIVE';
