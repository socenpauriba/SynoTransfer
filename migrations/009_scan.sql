-- An unknown hash and a failed lookup are different from a clean result.
-- "accepted" records that an administrator released a detected file.
ALTER TABLE files ADD COLUMN scan text NOT NULL DEFAULT ''
  CHECK (scan IN ('','clean','unknown','flagged','accepted','unavailable')),
                  ADD COLUMN scan_hits integer NOT NULL DEFAULT 0;
