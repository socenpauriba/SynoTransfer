-- Historical batches already had per-file notices. Only pick up in-flight
-- requests for which no result has been announced.
ALTER TABLE batches ADD COLUMN summary_due boolean NOT NULL DEFAULT false;
UPDATE batches b SET summary_due=true
FROM links l WHERE b.link=l.id AND l.kind='request' AND l.options->>'notify'='true'
 AND EXISTS(SELECT 1 FROM files f WHERE f.batch=b.id AND f.state IN ('uploading','verifying','delivering'))
 AND NOT EXISTS(SELECT 1 FROM files f WHERE f.batch=b.id AND f.notified);
CREATE INDEX batches_summary_due ON batches(created) WHERE summary_due;

-- A receipt binds the verified contents to the object returned by File Station.
-- Empty metadata identifies older deliveries that require an initial hash check.
ALTER TABLE files ADD COLUMN saved_identity text NOT NULL DEFAULT '',
                  ADD COLUMN saved_revision text NOT NULL DEFAULT '';
