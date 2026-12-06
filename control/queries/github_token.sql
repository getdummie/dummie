-- name: CreateGitHubTokenIntegration :one
INSERT INTO integrations (owner_id, name, kind, readonly, all_repos, token_enc, token_login)
VALUES ($1, $2, 'github-token', $3, true, $4, $5)
RETURNING *;

-- name: UpdateGitHubTokenIntegrationToken :execrows
UPDATE integrations
SET token_enc = $3, token_login = $4, updated_at = now()
WHERE id = $1 AND owner_id = $2 AND kind = 'github-token';

-- name: ListGitHubTokenGrantsForVM :many
-- Same load-bearing predicate as ListIntegrationGrantsForVM: client_id comes
-- from the calling host's own token, never from the request.
SELECT i.id          AS integration_id,
       i.name        AS integration_name,
       i.owner_id,
       i.readonly,
       i.token_enc,
       v.id          AS vm_pk,
       v.name        AS vm_name
FROM vms v
JOIN vm_integrations vi ON vi.vm_id = v.id
JOIN integrations i ON i.id = vi.integration_id AND i.kind = 'github-token'
WHERE v.client_id = sqlc.arg(client_id)
  AND v.ip = sqlc.arg(vm_ip)
  AND i.owner_id = v.created_by
ORDER BY i.readonly, i.name;

-- name: CountVMIntegrationsOfKind :one
SELECT count(*) FROM vm_integrations vi
JOIN integrations i ON i.id = vi.integration_id
WHERE vi.vm_id = $1 AND i.kind = $2;
