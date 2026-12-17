-- 0003: Wave 2 Group C, Step 1. Two tables behind the Wave 2 endpoints:
--   identifier_mapping  Identifier_Mapping rows (contract A4) — per-Project, per-row CRUD (D1).
--   search_history      a user's own confirmed searches (contract A3, D5).
-- Forward-only, same style as 0001. gen_random_uuid() is built in from PostgreSQL 13.
--
-- Note: 0001 already defines a richer SEARCH table for the full result model. Step 1 records only
-- what the history endpoint needs in this dedicated table; consolidating the two is deferred to
-- Step 2 when real result recording (RESULT_REF, result_count) lands.

CREATE TABLE identifier_mapping (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id    uuid NOT NULL REFERENCES project(id),
    type          text NOT NULL,         -- machine key, e.g. cif
    label         text NOT NULL,         -- human label, e.g. CIF
    loki_label    text NOT NULL,         -- Loki stream label it maps to, e.g. customer_id
    value_format  text NOT NULL DEFAULT '', -- optional regular expression for the value
    UNIQUE (project_id, type)
);

CREATE TABLE search_history (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    project_id   uuid NOT NULL REFERENCES project(id),
    environment  text NOT NULL,
    mode         text NOT NULL,          -- provenance label: manual or natural_language (D4)
    filter_set   jsonb NOT NULL DEFAULT '{}',
    at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX search_history_user_idx ON search_history(user_id, at DESC);
