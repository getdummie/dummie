-- name: GetVMForUser :one
SELECT * FROM vms
WHERE id = sqlc.arg(id)
  AND (created_by = sqlc.arg(user_id)
       OR EXISTS (SELECT 1 FROM vm_shares s WHERE s.vm_id = vms.id AND s.user_id = sqlc.arg(user_id)));

-- name: CountVMsForUser :one
SELECT count(*) FROM vms
WHERE created_by = sqlc.arg(user_id)
   OR EXISTS (SELECT 1 FROM vm_shares s WHERE s.vm_id = vms.id AND s.user_id = sqlc.arg(user_id));

-- name: ListVMsForUser :many
SELECT * FROM vms
WHERE created_by = sqlc.arg(user_id)
   OR EXISTS (SELECT 1 FROM vm_shares s WHERE s.vm_id = vms.id AND s.user_id = sqlc.arg(user_id))
ORDER BY created_at DESC
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);

-- name: ListVMShares :many
SELECT s.user_id, s.created_at, u.username, u.first_name, u.last_name
FROM vm_shares s
JOIN users u ON u.id = s.user_id
WHERE s.vm_id = $1
ORDER BY u.username;

-- name: AddVMShare :exec
INSERT INTO vm_shares (vm_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteVMShare :execrows
DELETE FROM vm_shares
WHERE vm_id = $1 AND user_id = $2;

-- name: SearchUsersForShare :many
-- An email only matches whole, so the picker cannot be used to list addresses.
SELECT id, username, first_name, last_name
FROM users
WHERE id <> sqlc.arg(caller)
  AND (username ILIKE sqlc.arg(prefix)::text ESCAPE '\'
       OR first_name ILIKE sqlc.arg(prefix)::text ESCAPE '\'
       OR last_name ILIKE sqlc.arg(prefix)::text ESCAPE '\'
       OR lower(email) = lower(sqlc.arg(term)::text))
ORDER BY username
LIMIT 10;
