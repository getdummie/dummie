-- name: CreateVM :one
INSERT INTO vms (client_id, name, boot, cpus, memory_mib, disk_mib, spec, created_by, default_port, public_ports, default_user, kernel_id, osimage_id, disk_backend)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: MarkVMRunning :exec
UPDATE vms
SET status     = 'running',
    vm_id      = $2,
    boot       = $3,
    cpus       = $4,
    memory_mib = $5,
    ip         = $6,
    last_error = '',
    started_at = now(),
    updated_at = now()
WHERE id = $1;

-- name: MarkVMFailed :exec
UPDATE vms
SET status = 'failed', last_error = $2, updated_at = now()
WHERE id = $1;

-- name: UpsertVMFromInventory :exec
INSERT INTO vms (client_id, vm_id, name, status, boot, cpus, memory_mib, ip, created_at, started_at, boot_record, disk_backend, reported_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, now())
ON CONFLICT (client_id, vm_id) WHERE vm_id <> '' DO UPDATE
SET status      = EXCLUDED.status,
    boot        = EXCLUDED.boot,
    cpus        = EXCLUDED.cpus,
    memory_mib  = EXCLUDED.memory_mib,
    ip          = EXCLUDED.ip,
    boot_record = EXCLUDED.boot_record,
    started_at  = COALESCE(vms.started_at, EXCLUDED.started_at),
    reported_at = now(),
    updated_at  = now();

-- name: MarkMissingVMsGone :exec
UPDATE vms
SET status = 'gone', updated_at = now()
WHERE client_id = $1
  AND vm_id <> ''
  AND status IN ('running', 'stopped')
  AND NOT (vm_id = ANY(sqlc.arg(vm_ids)::text[]));

-- name: DeleteAdoptedVM :exec
DELETE FROM vms
WHERE client_id = $1 AND vm_id = $2 AND id <> $3;

-- name: SetVMStatus :exec
UPDATE vms
SET status = $2, last_error = '', reported_at = now(), updated_at = now()
WHERE id = $1;

-- name: SetVMLastError :exec
UPDATE vms
SET last_error = $2, updated_at = now()
WHERE id = $1;

-- name: GetVM :one
SELECT * FROM vms
WHERE id = $1;

-- name: CountVMs :one
SELECT count(*) FROM vms;

-- name: ListVMs :many
SELECT * FROM vms
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountVMsByClient :one
SELECT count(*) FROM vms
WHERE client_id = $1;

-- name: ListVMsByClient :many
SELECT * FROM vms
WHERE client_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetVMByClientIP :one
-- client_id comes from the calling host's own token, so a host only ever names its own vms.
SELECT * FROM vms
WHERE client_id = sqlc.arg(client_id)
  AND ip = sqlc.arg(vm_ip)
  AND status <> 'gone'
ORDER BY updated_at DESC
LIMIT 1;

-- name: GetVMForOwner :one
SELECT * FROM vms
WHERE id = $1 AND created_by = $2;

-- name: GetVMForOwnerByHostname :one
SELECT v.id
FROM vms v
JOIN clients a ON a.id = v.client_id
JOIN domains d ON d.id = a.domain_id
WHERE v.name = sqlc.arg(name)
  AND d.tld = sqlc.arg(domain_tld)
  AND v.status <> 'gone'
  AND (sqlc.arg(is_admin)::boolean OR v.created_by = sqlc.arg(owner_id)
       OR EXISTS (SELECT 1 FROM vm_shares s WHERE s.vm_id = v.id AND s.user_id = sqlc.arg(owner_id)));

-- name: SumActiveVMUsageByOwner :one
SELECT COALESCE(SUM(cpus), 0)::int AS cpus,
       COALESCE(SUM(memory_mib), 0)::int AS memory_mib,
       COALESCE(SUM(disk_mib), 0)::int AS disk_mib
FROM vms
WHERE created_by = $1
  AND status IN ('pending', 'running', 'stopped');

-- name: SumActiveVMUsageByOwners :many
SELECT created_by,
       COALESCE(SUM(cpus), 0)::int AS cpus,
       COALESCE(SUM(memory_mib), 0)::int AS memory_mib,
       COALESCE(SUM(disk_mib), 0)::int AS disk_mib
FROM vms
WHERE created_by = ANY(sqlc.arg(owners)::uuid[])
  AND status IN ('pending', 'running', 'stopped')
GROUP BY created_by;

-- name: ListProxySSHUsersByClient :many
-- session_user is the account a session lands in: this vm's own override if it
-- has one, otherwise the user its os image declared. The image user is read from
-- the spec rather than the osimages row because the spec is the vm's own copy, so
-- editing the image afterwards does not move a running vm to a different account.
SELECT v.ip AS vm_ip, v.vm_id AS host_vm_id, v.name AS vm_name, u.public_key,
       COALESCE(NULLIF(v.default_user, ''), v.spec->'image'->>'user', '')::text AS session_user
FROM vms v
JOIN users u ON u.id = v.created_by
     OR u.id IN (SELECT s.user_id FROM vm_shares s WHERE s.vm_id = v.id)
WHERE v.client_id = $1
  AND v.ip <> ''
  AND v.status <> 'gone'
  AND u.public_key <> ''
ORDER BY v.created_at, v.vm_id, u.username;

-- name: ListProxyRDPUsersByClient :many
SELECT v.id AS vm_pk, v.ip AS vm_ip, v.vm_id AS host_vm_id, v.name AS vm_name, v.rdp_nonce,
       COALESCE(NULLIF(v.default_user, ''), v.spec->'image'->>'user', '')::text AS session_user
FROM vms v
WHERE v.client_id = $1
  AND v.ip <> ''
  AND v.status <> 'gone'
ORDER BY v.created_at, v.vm_id;

-- name: ListProxyHTTPRoutesByClient :many
SELECT v.name AS vm_name, v.ip AS vm_ip, v.vm_id AS host_vm_id,
       v.default_port, v.public_ports, d.tld AS domain_tld,
       COALESCE(NULLIF(v.default_user, ''), v.spec->'image'->>'user', '')::text AS session_user
FROM vms v
JOIN clients a ON a.id = v.client_id
JOIN domains d ON d.id = a.domain_id
WHERE v.client_id = $1
  AND v.ip <> ''
  AND v.status <> 'gone'
ORDER BY v.created_at, v.vm_id;

-- name: UpdateVMPortsForOwner :one
UPDATE vms
SET default_port = $3,
    public_ports = $4,
    updated_at   = now()
WHERE id = $1 AND created_by = $2
RETURNING *;

-- name: UpdateVMDefaultUserForOwner :one
-- An empty default_user means "whatever the os image declared", which is how a
-- vm starts out and how it goes back to following its image.
UPDATE vms
SET default_user = sqlc.arg(default_user),
    updated_at   = now()
WHERE id = sqlc.arg(id) AND created_by = sqlc.arg(created_by)
RETURNING *;

-- name: UpdateVMSizeForOwner :one
-- The spec goes with the sizes so a vm copied from this one is copied at the
-- size it has now rather than the one it was created with.
UPDATE vms
SET cpus       = sqlc.arg(cpus),
    memory_mib = sqlc.arg(memory_mib),
    disk_mib   = sqlc.arg(disk_mib),
    spec       = sqlc.arg(spec),
    kernel_id  = sqlc.arg(kernel_id),
    updated_at = now()
WHERE id = sqlc.arg(id) AND created_by = sqlc.arg(created_by)
RETURNING *;

-- name: DeleteVM :exec
DELETE FROM vms
WHERE id = $1;

-- name: FailPendingVMsForClient :exec
UPDATE vms
SET status = 'failed', last_error = $2, updated_at = now()
WHERE client_id = $1 AND status = 'pending';

-- name: FailAllPendingVMs :exec
UPDATE vms
SET status = 'failed', last_error = $1, updated_at = now()
WHERE status = 'pending';

-- name: RotateVMRDPNonceForOwner :one
UPDATE vms
SET rdp_nonce  = gen_random_uuid()::text,
    updated_at = now()
WHERE id = $1 AND created_by = $2
RETURNING *;

-- name: BeginVMDiskMove :one
UPDATE vms
SET disk_moving = true, last_error = '', updated_at = now()
WHERE id = $1
  AND status = 'stopped'
  AND disk_backend = 'local'
  AND NOT disk_moving
RETURNING *;

-- name: FinishVMDiskMove :exec
UPDATE vms
SET disk_backend = 'fsx', disk_moving = false, local_disk_kept = true, last_error = '', updated_at = now()
WHERE id = $1;

-- name: FailVMDiskMove :exec
UPDATE vms
SET disk_moving = false, last_error = $2, updated_at = now()
WHERE id = $1;

-- name: ClearVMLocalDiskKept :exec
UPDATE vms
SET local_disk_kept = false, updated_at = now()
WHERE id = $1;

-- name: BeginVMHostMove :one
UPDATE vms
SET host_moving_to = sqlc.arg(host_moving_to), last_error = '', updated_at = now()
WHERE id = sqlc.arg(id)
  AND (status = 'stopped' OR (sqlc.arg(offline)::bool AND status = 'running'))
  AND disk_backend = 'fsx'
  AND NOT disk_moving
  AND host_moving_to IS NULL
  AND client_id IS DISTINCT FROM sqlc.arg(host_moving_to)
RETURNING *;

-- name: SwitchVMHost :execrows
UPDATE vms
SET client_id       = sqlc.arg(to_client),
    vm_id           = sqlc.arg(to_vm_id),
    ip              = sqlc.arg(ip),
    status          = 'stopped',
    host_moving_to  = NULL,
    local_disk_kept = false,
    last_error      = '',
    reported_at     = now(),
    updated_at      = now()
WHERE id = sqlc.arg(id)
  AND client_id IS NOT DISTINCT FROM sqlc.narg(from_client)::uuid
  AND vm_id = sqlc.arg(from_vm_id);

-- name: ParkVM :execrows
-- Takes an fsx vm off its host without giving it another one.
UPDATE vms
SET client_id       = NULL,
    ip              = '',
    status          = 'stopped',
    local_disk_kept = false,
    last_error      = '',
    updated_at      = now()
WHERE id = $1
  AND client_id = $2
  AND disk_backend = 'fsx'
  AND NOT disk_moving
  AND host_moving_to IS NULL;

-- name: FailVMHostMove :exec
UPDATE vms
SET host_moving_to = NULL, last_error = $2, updated_at = now()
WHERE id = $1;

-- name: InsertVMHostEviction :exec
INSERT INTO vm_host_evictions (machine_id, vm_id, vm)
VALUES ($1, $2, $3)
ON CONFLICT (machine_id, vm_id) DO NOTHING;

-- name: ListVMHostEvictions :many
SELECT * FROM vm_host_evictions
WHERE machine_id = $1;

-- name: DeleteVMHostEviction :exec
DELETE FROM vm_host_evictions
WHERE machine_id = $1 AND vm_id = $2;

-- name: ListAllVMsByClient :many
SELECT * FROM vms
WHERE client_id = $1
ORDER BY created_at;

-- name: DeleteVMsWithoutVolumeByClient :exec
-- Local vms, and fsx ones control holds no volume for, such as a stale copy a
-- host reported. Their fsx disks are not touched.
DELETE FROM vms
WHERE client_id = $1
  AND NOT EXISTS (SELECT 1 FROM fsx_disks d WHERE d.vm = vms.id);
