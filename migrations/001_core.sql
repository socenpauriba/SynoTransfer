-- The migration runner wraps each version in one transaction.
CREATE TABLE settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 config jsonb NOT NULL,
 revision integer NOT NULL DEFAULT 1
);
CREATE TABLE members (
 name text PRIMARY KEY, factor text NOT NULL DEFAULT '', last_code bigint NOT NULL DEFAULT 0,
 grant_box text NOT NULL DEFAULT '', valid_until timestamptz NOT NULL DEFAULT now(),
 language text NOT NULL DEFAULT 'ca', notify boolean NOT NULL DEFAULT true, modified timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE sessions (
 id text PRIMARY KEY, name text NOT NULL REFERENCES members,
 created timestamptz NOT NULL DEFAULT now(), seen timestamptz NOT NULL DEFAULT now(), expires timestamptz NOT NULL,
 client text NOT NULL DEFAULT ''
);
CREATE INDEX sessions_name ON sessions(name);
CREATE TABLE links (
 id text PRIMARY KEY, owner text NOT NULL REFERENCES members,
 kind text NOT NULL CHECK (kind IN ('send','request','share')),
 state text NOT NULL CHECK (state IN ('draft','active','revoked','expired')),
 options jsonb NOT NULL, password text NOT NULL DEFAULT '', manifest jsonb NOT NULL DEFAULT '[]',
 created timestamptz NOT NULL DEFAULT now(), expires timestamptz, changed timestamptz NOT NULL DEFAULT now(),
 uses bigint NOT NULL DEFAULT 0, visits bigint NOT NULL DEFAULT 0, bytes bigint NOT NULL DEFAULT 0,
 complete bigint NOT NULL DEFAULT 0, partial bigint NOT NULL DEFAULT 0,
 revision bigint NOT NULL DEFAULT 1
);
CREATE INDEX links_owner ON links(owner,created DESC);
CREATE INDEX links_expiry ON links(expires) WHERE state IN ('active','draft');
CREATE TABLE visitors (
 id text PRIMARY KEY, link text NOT NULL REFERENCES links, email text NOT NULL DEFAULT '',
 revision bigint NOT NULL, expires timestamptz NOT NULL, claimed boolean NOT NULL DEFAULT false,
 created timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX visitors_link ON visitors(link);
CREATE TABLE challenges (
 id text PRIMARY KEY, link text NOT NULL REFERENCES links, email text NOT NULL, code text NOT NULL,
 attempts int NOT NULL DEFAULT 0, expires timestamptz NOT NULL
);
CREATE TABLE batches (
 id text PRIMARY KEY, link text NOT NULL REFERENCES links, who text NOT NULL, fields jsonb NOT NULL DEFAULT '{}',
 created timestamptz NOT NULL DEFAULT now(), idempotency text NOT NULL,
 UNIQUE(link,who,idempotency)
);
CREATE INDEX batches_link ON batches(link,who);
CREATE TABLE files (
 id text PRIMARY KEY, link text NOT NULL REFERENCES links, batch text NOT NULL REFERENCES batches,
 who text NOT NULL, name text NOT NULL, size bigint NOT NULL CHECK(size>=0), fingerprint text NOT NULL,
 position bigint NOT NULL DEFAULT 0 CHECK(position>=0 AND position<=size),
 state text NOT NULL CHECK(state IN ('uploading','verifying','ready','delivering','saved','pending','error','cancelled','expired','uncertain')),
 digest text NOT NULL DEFAULT '', receipt text NOT NULL DEFAULT '', reason text NOT NULL DEFAULT '',
 created timestamptz NOT NULL DEFAULT now(), changed timestamptz NOT NULL DEFAULT now(),
 retry_at timestamptz NOT NULL DEFAULT now(), retries int NOT NULL DEFAULT 0, 
 destination text NOT NULL DEFAULT '', attempted boolean NOT NULL DEFAULT false, 
 pending_since timestamptz, warned timestamptz, approver text NOT NULL DEFAULT '', purged boolean NOT NULL DEFAULT false,
 UNIQUE(batch,name)
);
CREATE INDEX files_actor ON files(link,who,created);
CREATE INDEX files_work ON files(state,retry_at) WHERE NOT purged;
CREATE TABLE chunks (
 file text NOT NULL REFERENCES files ON DELETE CASCADE,
 pos bigint NOT NULL, n integer NOT NULL, digest text NOT NULL,
 PRIMARY KEY(file,pos)
);
CREATE TABLE events (
 id bigserial PRIMARY KEY, occurred timestamptz NOT NULL DEFAULT now(),
 actor text NOT NULL, action text NOT NULL, link text NOT NULL DEFAULT '', item text NOT NULL DEFAULT '',
 amount bigint NOT NULL DEFAULT 0, reason text NOT NULL DEFAULT ''
);
CREATE INDEX events_recent ON events(link,occurred DESC);
CREATE TABLE outbox (
 id text PRIMARY KEY, dedupe text UNIQUE NOT NULL, link text NOT NULL DEFAULT '',
 kind text NOT NULL, payload text NOT NULL, provider text NOT NULL, 
 status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','sending','accepted','failed','uncertain','captured','delivered','expired')),
 created timestamptz NOT NULL DEFAULT now(), changed timestamptz NOT NULL DEFAULT now(),
 available timestamptz NOT NULL DEFAULT now(), attempts int NOT NULL DEFAULT 0, result text NOT NULL DEFAULT ''
);
CREATE INDEX outbox_work ON outbox(available) WHERE status='queued';
CREATE TABLE counters (
 id text PRIMARY KEY, n integer NOT NULL DEFAULT 1, expires timestamptz NOT NULL
);
