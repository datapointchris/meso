-- Gives role :owner its database and every object in it, and gives role :app what the database's
-- serving process needs, and no DDL. Run it as the server's superuser, in that database, once
-- both roles exist:
--
--   psql -X -q -At -d <database> -v owner=<database> -v app=<database>_app [-v connect=<role>] -f converge-owner-and-app-role.sql
--
-- k3s's reconcile-databases.sh runs it for each declared database on every pass. So does
-- converge-postgres-roles, on each host whose docker-compose stack declares postgres_database.
-- The two layouts therefore come from one file.
--
-- Everything is read first, so a pass that finds it all in place writes nothing and prints
-- nothing. Otherwise it prints one line for each part it changed. Given -v check=1, it prints a
-- line for each part out of place, and writes nothing.
--
-- The database belongs to role :owner. Only that role, role :app and the role -v connect names
-- may connect, so one app's roles open no other app's database. PUBLIC holds nothing on it.
--
-- The owner owns each schema, table, view, sequence and routine in the database's own schemas.
-- An index and a column's own sequence follow their table, and an extension's members stay the
-- extension's. A schema owned by pg_database_owner, as public is, already belongs to whichever
-- role owns the database.
--
-- Role :app gets USAGE on each schema without CREATE, SELECT, INSERT, UPDATE and DELETE
-- on each table and view, and USAGE on each sequence. Default privileges give it the same on
-- what role :owner creates later, so a migration's new table reaches it at once.
--
-- The migrations own any narrowing of a table's grant, such as an audit trail that is read-only
-- to the app. So a table where role :app holds any of the four is left as it is. Only one where it
-- holds none, such as a table made by hand as the superuser, is granted all four. A migration
-- that takes all four away therefore sees them come back on the next pass.
--
-- The check takes no lock that waits on a running migration. The CASE keeps has_sequence_privilege
-- off other relations, since Postgres may test a WHERE's conditions in any order.
\set ON_ERROR_STOP on
SET client_min_messages = warning;

-- An empty name reads as no role, since psql leaves an unset variable in the text unexpanded.
\if :{?connect}
\else
\set connect ''
\endif

-- The schemas that hold an app's objects. pg_toast and each session's temporary schema start pg_.
\set user_schemas 'nspname <> ''information_schema'' AND NOT starts_with(nspname, ''pg_'')'

-- Each object role :owner does not own, by name, with the statement that gives it to the owner.
\set unowned 'SELECT nspname AS name, format(''ALTER SCHEMA %I OWNER TO %I'', nspname, :''owner'') AS statement FROM pg_namespace WHERE :user_schemas AND nspowner NOT IN (:''owner''::regrole, ''pg_database_owner''::regrole) UNION ALL SELECT c.oid::regclass::text, format(''ALTER %s %s OWNER TO %I'', CASE c.relkind WHEN ''S'' THEN ''SEQUENCE'' WHEN ''v'' THEN ''VIEW'' WHEN ''m'' THEN ''MATERIALIZED VIEW'' WHEN ''f'' THEN ''FOREIGN TABLE'' ELSE ''TABLE'' END, c.oid::regclass, :''owner'') FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE :user_schemas AND c.relkind IN (''r'', ''p'', ''v'', ''m'', ''f'', ''S'') AND c.relowner <> :''owner''::regrole AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = ''pg_class''::regclass AND d.objid = c.oid AND (d.deptype = ''e'' OR (c.relkind = ''S'' AND d.deptype IN (''a'', ''i'')))) UNION ALL SELECT p.oid::regprocedure::text, format(''ALTER ROUTINE %s OWNER TO %I'', p.oid::regprocedure, :''owner'') FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE :user_schemas AND p.proowner <> :''owner''::regrole AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = ''pg_proc''::regclass AND d.objid = p.oid AND d.deptype = ''e'')'

-- has_table_privilege is true when the role holds any privilege in the list.
\set ungranted_tables 'FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE :user_schemas AND c.relkind IN (''r'', ''p'', ''v'', ''m'', ''f'') AND NOT has_table_privilege(:''app'', c.oid, ''SELECT, INSERT, UPDATE, DELETE'')'

-- A NULL datacl means the defaults, under which PUBLIC may connect.
SELECT pg_get_userbyid(datdba) = :'owner'
    AND datacl IS NOT NULL
    AND NOT EXISTS (SELECT FROM aclexplode(datacl) WHERE grantee = 0)
    AND has_database_privilege(:'app', datname, 'CONNECT')
    AND (nullif(:'connect', '') IS NULL OR has_database_privilege(nullif(:'connect', ''), datname, 'CONNECT'))
  AS held FROM pg_database WHERE datname = current_database() \gset

SELECT NOT EXISTS (:unowned) AS owned \gset

SELECT NOT EXISTS (SELECT FROM pg_namespace WHERE :user_schemas
      AND (NOT has_schema_privilege(:'app', oid, 'USAGE') OR has_schema_privilege(:'app', oid, 'CREATE')))
    AND NOT EXISTS (SELECT :ungranted_tables)
    AND NOT EXISTS (SELECT FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
      WHERE :user_schemas AND CASE WHEN c.relkind = 'S' THEN NOT has_sequence_privilege(:'app', c.oid, 'USAGE') END)
    AND (SELECT count(*) FROM pg_default_acl d, aclexplode(d.defaclacl) a
      WHERE d.defaclrole = :'owner'::regrole AND d.defaclnamespace = 0 AND a.grantee = :'app'::regrole
      AND d.defaclobjtype::text || a.privilege_type IN ('rSELECT', 'rINSERT', 'rUPDATE', 'rDELETE', 'SUSAGE', 'nUSAGE')) = 6
  AS granted \gset

SELECT string_agg(name, ', ' ORDER BY name) AS reowned FROM (:unowned) AS unowned \gset
SELECT coalesce(string_agg(n.nspname || '.' || c.relname, ', ' ORDER BY n.nspname, c.relname), 'none') AS ungranted
  :ungranted_tables \gset

\if :held
\elif :{?check}
SELECT format('database %s is not owned by role %s, or PUBLIC may connect, or role %s may not',
  current_database(), :'owner', concat_ws(' or role ', :'app', nullif(:'connect', '')));
\else
SELECT statement FROM unnest(ARRAY[
    format('ALTER DATABASE %I OWNER TO %I', current_database(), :'owner'),
    format('REVOKE ALL ON DATABASE %I FROM PUBLIC', current_database())
  ]) AS statement
\gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), role)
  FROM unnest(ARRAY[:'app', nullif(:'connect', '')]) AS role WHERE role IS NOT NULL
\gexec
SELECT format('set database %s''s owner to role %s, and its access to that role and role %s',
  current_database(), :'owner', concat_ws(' and role ', :'app', nullif(:'connect', '')));
\endif

\if :owned
\elif :{?check}
SELECT format('role %s does not own %s', :'owner', :'reowned');
\else
SELECT statement FROM (:unowned) AS unowned
\gexec
SELECT format('gave role %s ownership of %s', :'owner', :'reowned');
\endif

\if :granted
\elif :{?check}
SELECT format('role %s lacks its grants on database %s, and holds none of the four on its tables %s',
  :'app', current_database(), :'ungranted');
\else
-- CREATE is revoked from PUBLIC too, since PUBLIC holding it on a schema gives every role DDL
-- there, the app role included.
ALTER DEFAULT PRIVILEGES FOR ROLE :"owner" GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO :"app";
ALTER DEFAULT PRIVILEGES FOR ROLE :"owner" GRANT USAGE ON SEQUENCES TO :"app";
ALTER DEFAULT PRIVILEGES FOR ROLE :"owner" GRANT USAGE ON SCHEMAS TO :"app";
SELECT statement FROM pg_namespace, unnest(ARRAY[
    format('GRANT USAGE ON SCHEMA %I TO %I', nspname, :'app'),
    format('REVOKE CREATE ON SCHEMA %I FROM PUBLIC, %I', nspname, :'app'),
    format('GRANT USAGE ON ALL SEQUENCES IN SCHEMA %I TO %I', nspname, :'app')
  ]) AS statement
  WHERE :user_schemas
\gexec
SELECT format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.%I TO %I', n.nspname, c.relname, :'app') :ungranted_tables
\gexec
SELECT format('granted role %s DML on database %s''s tables it held none on (%s) and usage on its sequences, now and on what role %s creates, and no DDL',
  :'app', current_database(), :'ungranted', :'owner');
\endif
