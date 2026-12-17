-- A vm on FSx outlives its host: with no other host to move to, it is kept
-- without one until somebody picks a new host for it.
ALTER TABLE vms ALTER COLUMN client_id DROP NOT NULL;
