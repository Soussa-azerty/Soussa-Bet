-- 0001 roles.
-- `app` is what the API and the worker run as: it reads and writes data but can never change the schema.
-- `migrator` owns the schema and runs migrations. Both are NOLOGIN groups; the login users created by the
-- server setup (plan Task 2.4) are members. Roles are server-wide, so creating them is idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'app') THEN
        CREATE ROLE app NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'migrator') THEN
        CREATE ROLE migrator NOLOGIN;
    END IF;
END
$$;

REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO app;
GRANT USAGE, CREATE ON SCHEMA public TO migrator;
