CREATE TABLE vm_shares (
    vm_id      UUID NOT NULL REFERENCES vms(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (vm_id, user_id)
);

CREATE INDEX idx_vm_shares_user_id ON vm_shares (user_id);
