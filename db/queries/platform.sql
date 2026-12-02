-- name: GetPlatformMeta :one
SELECT id, install_id, schema_phase, created_at
FROM platform_meta
WHERE id = 1;
