-- Author edits must not invalidate receipts or pause an active upload.
ALTER TABLE links ADD COLUMN edit_version bigint NOT NULL DEFAULT 1;
-- Keyed digests let a client safely retry a creation after losing the response.
ALTER TABLE links ADD COLUMN request_digest text NOT NULL DEFAULT '';
ALTER TABLE batches ADD COLUMN request_digest text NOT NULL DEFAULT '';
