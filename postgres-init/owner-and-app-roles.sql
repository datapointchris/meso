-- The dev and test stacks' two login roles. The Postgres image runs this once,
-- as the superuser, in the database POSTGRES_DB names. A deployment's roles come
-- from its host instead, with passwords of their own.
--
-- meso owns the database and runs the migrations. meso_app is what the server
-- logs in as: DML on every table meso creates, now or later, and no DDL.
CREATE ROLE meso LOGIN PASSWORD 'meso';
CREATE ROLE meso_app LOGIN PASSWORD 'meso_app';

-- Owning the database gives meso the public schema too, through pg_database_owner.
DO $$
BEGIN
  EXECUTE format('ALTER DATABASE %I OWNER TO meso', current_database());
  EXECUTE format('GRANT CONNECT ON DATABASE %I TO meso_app', current_database());
END
$$;

GRANT USAGE ON SCHEMA public TO meso_app;
ALTER DEFAULT PRIVILEGES FOR ROLE meso GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO meso_app;
ALTER DEFAULT PRIVILEGES FOR ROLE meso GRANT USAGE ON SEQUENCES TO meso_app;
