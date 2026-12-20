\set ON_ERROR_STOP on
\set role_secret `cat /run/secrets/role`
SET password_encryption = 'scram-sha-256';
CREATE ROLE st_app NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION LOGIN PASSWORD :'role_secret';
\unset role_secret
REVOKE ALL ON DATABASE synotransfer FROM PUBLIC;
GRANT CONNECT ON DATABASE synotransfer TO st_app;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE, CREATE ON SCHEMA public TO st_app;
