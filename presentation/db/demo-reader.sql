-- Read-only database role for the demo-events service. Run by the
-- `demo-reader-role` Compose service on every start of the presentation, so it
-- is repeatable. It is not a migration: the ActionFlow schema stays unchanged.
-- `password` is a psql variable.
SELECT 'CREATE ROLE demo_reader'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'demo_reader')
\gexec

ALTER ROLE demo_reader WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT CONNECTION LIMIT 5 PASSWORD :'password';
ALTER ROLE demo_reader SET default_transaction_read_only = on;

-- The event table only: no access to tasks or idempotency_keys.
GRANT USAGE ON SCHEMA public TO demo_reader;
GRANT SELECT ON outbox_events TO demo_reader;
