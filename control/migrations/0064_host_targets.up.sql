ALTER TABLE vm_network_targets DROP CONSTRAINT vm_network_targets_kind_check;
ALTER TABLE vm_network_targets ADD CONSTRAINT vm_network_targets_kind_check
    CHECK (kind IN ('domain', 'ip', 'host'));

ALTER TABLE vm_network_targets DROP CONSTRAINT vm_network_targets_shape;
ALTER TABLE vm_network_targets ADD CONSTRAINT vm_network_targets_shape CHECK (
    (kind = 'domain' AND transport = '' AND ports IN ('', '80', '443', '80,443', 'none'))
    OR
    (kind IN ('ip', 'host') AND transport IN ('tcp', 'udp', 'any'))
    OR
    (kind = 'ip' AND transport = 'icmp' AND ports = '')
);

ALTER TABLE destination_group_entries DROP CONSTRAINT destination_group_entries_kind_check;
ALTER TABLE destination_group_entries ADD CONSTRAINT destination_group_entries_kind_check
    CHECK (kind IN ('domain', 'ip', 'host'));

ALTER TABLE destination_group_entries DROP CONSTRAINT destination_group_entries_shape;
ALTER TABLE destination_group_entries ADD CONSTRAINT destination_group_entries_shape CHECK (
    (kind = 'domain' AND transport = '' AND ports IN ('', '80', '443', '80,443', 'none'))
    OR
    (kind IN ('ip', 'host') AND transport IN ('tcp', 'udp', 'any'))
    OR
    (kind = 'ip' AND transport = 'icmp' AND ports = '')
);
