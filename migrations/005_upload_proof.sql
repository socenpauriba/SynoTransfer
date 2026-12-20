-- A browser can commit to the entire sequence of SHA-256 block digests
-- before sending the first byte, even when thousands of files are queued.
ALTER TABLE files ADD COLUMN proof text NOT NULL DEFAULT '';
