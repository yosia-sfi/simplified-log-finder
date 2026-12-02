-- 0002: audit_event is append-only for the application role (DD-16, Req 26.4).
-- The owner role runs migrations. The login role finder_app is created outside migrations
-- (deploy/postgres-init) because it needs a password; privileges are granted here if it exists.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'finder_app') THEN
        GRANT USAGE ON SCHEMA public TO finder_app;
        GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO finder_app;
        GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO finder_app;
        -- tables and sequences added by later migrations get the same rights
        ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO finder_app;
        ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO finder_app;
        -- audit_event: INSERT and SELECT only
        REVOKE UPDATE, DELETE, TRUNCATE ON audit_event FROM finder_app;
        -- the migration log is owner-only
        REVOKE ALL ON schema_migrations FROM finder_app;
    END IF;
END $$;

-- Defense in depth even for the owner: block UPDATE and DELETE on audit_event with a trigger.
-- (TRUNCATE is separately revoked above; a database superuser can still drop the trigger, which
-- the hash chain then detects.)
CREATE OR REPLACE FUNCTION audit_event_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_event is append-only';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER audit_event_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_event
    FOR EACH ROW EXECUTE FUNCTION audit_event_immutable();
