-- name: CreateTeachingAssignment :one
INSERT INTO teaching_assignments (
    teacher_id,
    class_id,
    unit_id
)
VALUES (
    $1,
    $2,
    $3
)
RETURNING *;


-- name: GetTeachingAssignment :one
SELECT *
FROM teaching_assignments
WHERE id = $1
LIMIT 1;


-- name: GetAllTeachingAssignments :many
SELECT *
FROM teaching_assignments
ORDER BY created_at DESC;


-- name: GetTeachingAssignmentsByTeacher :many
SELECT *
FROM teaching_assignments
WHERE teacher_id = $1
ORDER BY created_at DESC;


-- name: GetTeachingAssignmentsByClass :many
SELECT *
FROM teaching_assignments
WHERE class_id = $1
ORDER BY created_at DESC;


-- name: GetTeachingAssignmentsByUnit :many
SELECT *
FROM teaching_assignments
WHERE unit_id = $1
ORDER BY created_at DESC;


-- name: DeleteTeachingAssignment :exec
DELETE FROM teaching_assignments
WHERE id = $1;