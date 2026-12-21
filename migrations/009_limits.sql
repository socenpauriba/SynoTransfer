-- A NAS password alone must not register the first second factor. Only a keyed
-- digest of the one-time code is stored.
ALTER TABLE members ADD COLUMN enroll_code text NOT NULL DEFAULT '',
                    ADD COLUMN enroll_until timestamptz;
-- Repeated failures wait longer each time instead of locking an account.
ALTER TABLE counters ADD COLUMN ready timestamptz NOT NULL DEFAULT now();
-- An unfinished public upload cannot renew its reservation indefinitely.
ALTER TABLE files ADD COLUMN reserved_at timestamptz;
UPDATE files SET reserved_at=now() WHERE reserved AND state='uploading' AND NOT purged;
