-- Baseline query to verify database connectivity and sqlc code generation.
-- Domain queries will be added in their respective feature commits.

-- name: CheckDatabaseReadiness :one
SELECT 1::int AS ok;
