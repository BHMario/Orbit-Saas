-- User persistence queries.
-- Active users filter deleted_at IS NULL.

-- name: CreateUser :one
INSERT INTO users (
    name,
    email,
    password_hash,
    timezone
) VALUES (
    $1,
    $2,
    $3,
    $4
)
RETURNING
    id,
    name,
    email,
    email_verified_at,
    avatar_url,
    timezone,
    created_at,
    updated_at;

-- name: GetUserByID :one
SELECT
    id,
    name,
    email,
    email_verified_at,
    avatar_url,
    timezone,
    created_at,
    updated_at
FROM users
WHERE id = $1
  AND deleted_at IS NULL;

-- name: GetUserByEmailForAuth :one
SELECT
    id,
    name,
    email,
    password_hash,
    email_verified_at,
    avatar_url,
    timezone,
    created_at,
    updated_at
FROM users
WHERE email = $1
  AND deleted_at IS NULL;

-- name: UserExistsByEmail :one
SELECT EXISTS (
    SELECT 1
    FROM users
    WHERE email = $1
      AND deleted_at IS NULL
) AS exists;

-- name: UpdateUserPasswordHash :execrows
UPDATE users
SET
    password_hash = $2,
    updated_at = NOW()
WHERE id = $1
  AND deleted_at IS NULL;
