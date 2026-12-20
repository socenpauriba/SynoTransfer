-- Outgoing links keep their complete set. Incoming batches claim space per file.
-- All existing rows already have a reservation, including interrupted uploads.
ALTER TABLE files ADD COLUMN reserved boolean NOT NULL DEFAULT true;
ALTER TABLE files ADD CONSTRAINT written_bytes_reserved CHECK (reserved OR position=0);
CREATE INDEX files_reserved ON files(id) INCLUDE(size,position) WHERE reserved AND NOT purged;
