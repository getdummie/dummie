-- Fails while any vm has no host; give those a host first.
ALTER TABLE vms ALTER COLUMN client_id SET NOT NULL;
