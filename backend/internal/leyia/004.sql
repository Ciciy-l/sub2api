CREATE TABLE leyia.settings (
    name text PRIMARY KEY,
    revision bigint NOT NULL CHECK (revision > 0),
    value jsonb NOT NULL CHECK (jsonb_typeof(value) = 'object'),
    updated_at timestamptz NOT NULL DEFAULT now()
);
