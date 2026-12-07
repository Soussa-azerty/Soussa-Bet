-- Reverses 0001: gives the public schema back its default usage right and removes the two roles.
GRANT USAGE ON SCHEMA public TO PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'app') THEN
        REVOKE ALL ON SCHEMA public FROM app;
        DROP ROLE app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'migrator') THEN
        REVOKE ALL ON SCHEMA public FROM migrator;
        DROP ROLE migrator;
    END IF;
END
$$;
