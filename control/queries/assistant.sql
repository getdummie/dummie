-- name: GetAssistantConfig :one
SELECT * FROM assistant_config
LIMIT 1;

-- name: UpsertAssistantConfig :one
INSERT INTO assistant_config (id, enabled, format, base_url, model, region, sealed_key, updated_by, updated_at)
VALUES (true, $1, $2, $3, $4, $5, $6, $7, now())
ON CONFLICT (id) DO UPDATE SET
    enabled    = EXCLUDED.enabled,
    format     = EXCLUDED.format,
    base_url   = EXCLUDED.base_url,
    model      = EXCLUDED.model,
    region     = EXCLUDED.region,
    sealed_key = EXCLUDED.sealed_key,
    updated_by = EXCLUDED.updated_by,
    updated_at = now()
RETURNING *;

-- name: DeleteAssistantConfig :execrows
DELETE FROM assistant_config;

-- name: CreateAssistantConversation :one
INSERT INTO assistant_conversations (user_id, title)
VALUES ($1, $2)
RETURNING *;

-- name: ListAssistantConversations :many
SELECT * FROM assistant_conversations
WHERE user_id = $1
ORDER BY updated_at DESC
LIMIT 200;

-- name: GetAssistantConversation :one
SELECT * FROM assistant_conversations
WHERE id = $1 AND user_id = $2;

-- name: RenameAssistantConversation :one
UPDATE assistant_conversations
SET title = $3, updated_at = now()
WHERE id = $1 AND user_id = $2
RETURNING *;

-- name: TouchAssistantConversation :exec
UPDATE assistant_conversations
SET updated_at = now()
WHERE id = $1;

-- name: DeleteAssistantConversation :execrows
DELETE FROM assistant_conversations
WHERE id = $1 AND user_id = $2;

-- name: AddAssistantMessage :exec
INSERT INTO assistant_messages (conversation_id, message)
VALUES ($1, $2);

-- name: ListAssistantMessages :many
SELECT message FROM assistant_messages
WHERE conversation_id = $1
ORDER BY id;
