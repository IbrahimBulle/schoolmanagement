-- name: CreateTerm :one
INSERT INTO terms (
    name,
    year,
    start_date,
    end_date,
    school_id
)
VALUES (
    $1,
    $2,
    $3,
    $4,
    sqlc.arg(school_id)
)
RETURNING *;


-- name: GetTerm :one
SELECT *
FROM terms
WHERE id = $1 AND school_id = sqlc.arg(school_id)
LIMIT 1;

-- name: GetAllTerms :many
select * FROM terms where school_id = sqlc.arg(school_id) order by year desc, start_date desc;


-- name: GetTermsByYear :many
SELECT *
FROM terms
WHERE year = $1 AND school_id = sqlc.arg(school_id)
ORDER BY start_date;


-- name: GetActiveTerm :one
SELECT *
FROM terms
WHERE status = 'active' AND school_id = sqlc.arg(school_id)
LIMIT 1;


-- name: UpdateTerm :one
UPDATE terms
SET
    name = $2,
    year = $3,
    start_date = $4,
    end_date = $5,
    status = $6
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;


-- name: DeleteTerm :exec
DELETE FROM terms
WHERE id = $1 AND school_id = sqlc.arg(school_id);
