CREATE TABLE media (
 id text PRIMARY KEY, creator text NOT NULL, content bytea NOT NULL, kind text NOT NULL,
 created timestamptz NOT NULL DEFAULT now()
);
-- A DB restore with a different key or NAS must not silently serve other data.
CREATE TABLE installation (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 binding text NOT NULL
);
CREATE TABLE enrollment (
 id text PRIMARY KEY, name text NOT NULL, payload text NOT NULL, expires timestamptz NOT NULL
);
CREATE INDEX enrollment_name ON enrollment(name);
