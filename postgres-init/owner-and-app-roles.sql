-- The dev and test stacks' two login roles. The Postgres image runs this once,
-- as the superuser, in the database POSTGRES_DB names. A deployment's roles come
-- from its host instead, with passwords of their own.
--
-- meso owns the database and runs the migrations. meso_app is what the server
-- logs in as: DML on every table meso creates, now or later, and no DDL.
--
-- cluster/converge-owner-and-app-role.sql gives each role what it holds in
-- production. It is a byte copy of the role converge that the cluster's Postgres
-- and the compose host each run, taken at commit b02b8dcb of the repository that
-- declares the cluster. So a test runs with production's grants. The image runs
-- no file in a directory below its own, so it runs that copy only from here.
CREATE ROLE meso LOGIN PASSWORD 'meso';
CREATE ROLE meso_app LOGIN PASSWORD 'meso_app';

\set owner meso
\set app meso_app
\ir cluster/converge-owner-and-app-role.sql
