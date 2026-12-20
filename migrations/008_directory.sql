-- A re-used username must never inherit someone else's links or second factor.
-- Manual team accounts remain separate and do not require a directory.
ALTER TABLE members ADD COLUMN directory_uid integer;
CREATE UNIQUE INDEX members_directory_uid ON members(directory_uid) WHERE directory_uid IS NOT NULL;
