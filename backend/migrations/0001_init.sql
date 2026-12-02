-- 0001_init: every table in the design ER diagram (design.md, Data Models).
-- Forward-only. gen_random_uuid() is built in from PostgreSQL 13.

CREATE TABLE user_account (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    username        text NOT NULL UNIQUE,
    password_hash   text NOT NULL,
    disabled        boolean NOT NULL DEFAULT false,
    last_signin_at  timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE session (
    id            text PRIMARY KEY,
    user_id       uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    csrf_token    text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX session_user_idx ON session(user_id);

CREATE TABLE project (
    id    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code  text NOT NULL UNIQUE,
    name  text NOT NULL
);

CREATE TABLE environment (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  uuid NOT NULL REFERENCES project(id),
    name        text NOT NULL,
    -- not_available until a Source_Binding is approved (Req 5.6)
    state       text NOT NULL DEFAULT 'not_available' CHECK (state IN ('not_available','available')),
    UNIQUE (project_id, name)
);

CREATE TABLE membership (
    user_id         uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    environment_id  uuid NOT NULL REFERENCES environment(id),
    granted_by      uuid REFERENCES user_account(id),
    PRIMARY KEY (user_id, environment_id)
);

CREATE TABLE project_role (
    user_id     uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    project_id  uuid NOT NULL REFERENCES project(id),
    role        text NOT NULL CHECK (role IN ('business_admin','access_admin')),
    PRIMARY KEY (user_id, project_id, role)
);

CREATE TABLE unmask_grant (
    user_id         uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    environment_id  uuid NOT NULL REFERENCES environment(id),
    granted_by      uuid REFERENCES user_account(id),
    PRIMARY KEY (user_id, environment_id)
);

CREATE TABLE global_role (
    user_id  uuid NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    role     text NOT NULL CHECK (role IN ('pm','system_architect')),
    PRIMARY KEY (user_id, role)
);

CREATE TABLE source_binding (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id       uuid NOT NULL REFERENCES environment(id),
    kind                 text NOT NULL CHECK (kind IN ('loki','db')),
    endpoint             text NOT NULL,
    auth_type            text NOT NULL,
    -- names a secret file or environment variable on the host; never the secret itself (DD-20)
    secret_ref           text,
    selectors            jsonb NOT NULL DEFAULT '{}',
    limits               jsonb NOT NULL DEFAULT '{}',
    approved_by_devops   uuid REFERENCES user_account(id),
    approved_by_lead     text,
    approved_at          timestamptz,
    enabled              boolean NOT NULL DEFAULT false
);

CREATE TABLE dictionary_entry (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id    uuid NOT NULL REFERENCES project(id),
    term          text NOT NULL,
    synonyms      jsonb NOT NULL DEFAULT '[]',
    maps_to       jsonb NOT NULL DEFAULT '{}',
    confirmed_by  uuid REFERENCES user_account(id),
    retired       boolean NOT NULL DEFAULT false
);

CREATE TABLE identifier_type (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id     uuid NOT NULL REFERENCES project(id),
    name           text NOT NULL,
    synonyms       jsonb NOT NULL DEFAULT '[]',
    value_pattern  text,
    log_fields     jsonb NOT NULL DEFAULT '[]',
    db_columns     jsonb NOT NULL DEFAULT '[]',
    UNIQUE (project_id, name)
);

CREATE TABLE config_version (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   uuid NOT NULL REFERENCES project(id),
    kind         text NOT NULL CHECK (kind IN ('masking_rules','parser_rules','view_fields','params')),
    version      int  NOT NULL,
    body         jsonb NOT NULL,
    author       uuid,
    reviewed_by  uuid,
    active       boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, kind, version)
);
-- Exactly one active version per kind and Project.
CREATE UNIQUE INDEX config_version_one_active ON config_version(project_id, kind) WHERE active;

CREATE TABLE search (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES user_account(id),
    environment_id  uuid NOT NULL REFERENCES environment(id),
    mode            text NOT NULL,
    filter_set      jsonb NOT NULL,
    result_count    int,
    at              timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE result_ref (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    search_id  uuid NOT NULL REFERENCES search(id),
    source     text NOT NULL,
    line_ref   text NOT NULL   -- Source reference only; log content is never stored
);

CREATE TABLE escalation (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    search_id  uuid NOT NULL UNIQUE REFERENCES search(id),
    link_id    text NOT NULL UNIQUE,
    at         timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_event (
    seq             bigserial PRIMARY KEY,
    at              timestamptz NOT NULL DEFAULT now(),
    actor           uuid,
    action          text NOT NULL,
    project_id      uuid,
    environment     text,
    detail_masked   jsonb NOT NULL DEFAULT '{}',
    prev_hash       bytea NOT NULL,
    row_hash        bytea NOT NULL
);

CREATE TABLE metric_event (
    id          bigserial PRIMARY KEY,
    session_id  text,
    user_id     uuid,
    project_id  uuid,
    kind        text NOT NULL CHECK (kind IN ('search','view_open','raw_open','copy','escalation','session_start','session_end')),
    mode        text,
    at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ping_count (
    project_id  uuid NOT NULL REFERENCES project(id),
    week        date NOT NULL,
    period      text NOT NULL CHECK (period IN ('baseline','pilot')),
    count       int  NOT NULL CHECK (count >= 0),
    PRIMARY KEY (project_id, week, period)
);

CREATE TABLE source_outage (
    binding_id  uuid NOT NULL REFERENCES source_binding(id),
    started_at  timestamptz NOT NULL,
    ended_at    timestamptz
);
