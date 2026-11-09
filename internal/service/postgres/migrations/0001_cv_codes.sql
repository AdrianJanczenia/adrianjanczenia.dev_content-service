CREATE TABLE cv_codes (
    id uuid PRIMARY KEY,
    code_digest bytea NOT NULL UNIQUE CHECK (length(code_digest) = 32),
    note text NOT NULL DEFAULT '' CHECK (length(note) <= 1000),
    max_downloads integer CHECK (max_downloads > 0),
    download_count integer NOT NULL DEFAULT 0 CHECK (download_count >= 0),
    reserved_count integer NOT NULL DEFAULT 0 CHECK (reserved_count >= 0),
    expires_at timestamptz,
    active boolean NOT NULL DEFAULT true,
    created_by uuid NOT NULL,
    deactivated_by uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deactivated_at timestamptz,
    CONSTRAINT cv_codes_limit CHECK (max_downloads IS NULL OR download_count + reserved_count <= max_downloads),
    CONSTRAINT cv_codes_deactivation CHECK ((active AND deactivated_at IS NULL AND deactivated_by IS NULL)
        OR (NOT active AND deactivated_at IS NOT NULL AND deactivated_by IS NOT NULL))
);

CREATE INDEX cv_codes_created_idx ON cv_codes (created_at DESC, id DESC);

CREATE TABLE cv_download_grants (
    id uuid PRIMARY KEY,
    code_id uuid NOT NULL REFERENCES cv_codes(id),
    captcha_id text NOT NULL UNIQUE,
    language text NOT NULL CHECK (language IN ('pl', 'en')),
    token_digest bytea NOT NULL UNIQUE CHECK (length(token_digest) = 32),
    state text NOT NULL CHECK (state IN ('pending', 'redeemed', 'expired', 'revoked')),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    redeemed_at timestamptz
);

CREATE INDEX cv_download_grants_pending_idx ON cv_download_grants (expires_at)
    WHERE state = 'pending';

CREATE TABLE cv_code_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code_id uuid NOT NULL REFERENCES cv_codes(id),
    event_type text NOT NULL CHECK (event_type IN ('created', 'deactivated', 'reserved', 'redeemed', 'expired', 'revoked')),
    actor_id uuid,
    language text CHECK (language IN ('pl', 'en')),
    occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX cv_code_events_code_time_idx ON cv_code_events (code_id, occurred_at DESC, id DESC);
