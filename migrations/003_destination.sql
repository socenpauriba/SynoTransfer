CREATE TABLE delivery_folders (
 batch text NOT NULL REFERENCES batches, path text NOT NULL, identity text NOT NULL,
 PRIMARY KEY(batch,path)
);
ALTER TABLE files ADD COLUMN lease_until timestamptz;
ALTER TABLE files ADD COLUMN notified boolean NOT NULL DEFAULT false;
CREATE INDEX files_pending ON files(pending_since) WHERE NOT purged;
