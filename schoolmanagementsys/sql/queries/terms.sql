-- name: CreateTerm :one
INSERT INTO terms (
    name,
    year,
    start_date,
    end_date
)
VALUES (
    $1,
    $2,
    $3,
    $4
)
RETURNING *;


-- name: GetTerm :one
SELECT *
FROM terms
WHERE id = $1
LIMIT 1;

-- name: GetAllTerms :many
select * FROM terms;


-- name: GetTermsByYear :many
SELECT *
FROM terms
WHERE year = $1
ORDER BY start_date;


-- name: GetActiveTerm :one
SELECT *
FROM terms
WHERE status = 'active'
LIMIT 1;


-- name: UpdateTerm :one
UPDATE terms
SET
    name = $2,
    year = $3,
    start_date = $4,
    end_date = $5,
    status = $6
WHERE id = $1
RETURNING *;


-- name: DeleteTerm :exec
DELETE FROM terms
WHERE id = $1;