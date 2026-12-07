-- Database setup, once per PostgreSQL server (plan Task 2.4), before the first `soussabet migrate up`.
-- Run from an app VM (the database is private) as the server's admin (OVH: avnadmin), connected to its default database:
--   psql "$ADMIN_URL" -v api_password="$API_DB_PASSWORD" -v migrate_password="$MIGRATE_DB_PASSWORD" -f bootstrap.sql
-- Idempotent: a second run changes nothing but the two passwords (that is how they rotate).
-- Then, connected to soussabet as the admin: CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
\set ON_ERROR_STOP on

-- The group roles of migration 0001, created here first so the migrate login needs no CREATEROLE: 0001 then finds
-- them and only sets the schema rights.
SELECT 'CREATE ROLE app NOLOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'app') \gexec
SELECT 'CREATE ROLE migrator NOLOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'migrator') \gexec

-- Logins: the api and worker run as soussabet_api (in app); migrations run as soussabet_migrate (in migrator), which
-- owns the database and so the public schema (what 0001's REVOKE needs) and every table the migrations create.
SELECT format('%s ROLE soussabet_api LOGIN PASSWORD %L',
              CASE WHEN EXISTS (SELECT FROM pg_roles WHERE rolname = 'soussabet_api') THEN 'ALTER' ELSE 'CREATE' END,
              :'api_password') \gexec
SELECT format('%s ROLE soussabet_migrate LOGIN PASSWORD %L',
              CASE WHEN EXISTS (SELECT FROM pg_roles WHERE rolname = 'soussabet_migrate') THEN 'ALTER' ELSE 'CREATE' END,
              :'migrate_password') \gexec
GRANT app TO soussabet_api;
GRANT migrator TO soussabet_migrate;

-- CREATE DATABASE … OWNER needs the admin to be able to SET ROLE to the owner (PostgreSQL 16+).
GRANT soussabet_migrate TO CURRENT_USER WITH SET TRUE;
SELECT 'CREATE DATABASE soussabet OWNER soussabet_migrate'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'soussabet') \gexec

-- Only the two groups may connect (new databases let every login connect and create temp tables).
REVOKE ALL ON DATABASE soussabet FROM PUBLIC;
GRANT CONNECT ON DATABASE soussabet TO app, migrator;
