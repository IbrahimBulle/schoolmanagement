-- name: CreateTeachingAssignment :one
INSERT INTO teaching_assignments (
    teacher_id,
    class_id,
    unit_id,
    school_id
)
SELECT t.id, c.id, u.id, t.school_id
FROM teachers t
JOIN classes c ON c.id = sqlc.arg(class_id) AND c.school_id = t.school_id
JOIN units u ON u.id = sqlc.arg(unit_id) AND u.school_id = t.school_id
WHERE t.id = sqlc.arg(teacher_id)
  AND t.school_id = sqlc.arg(school_id)
RETURNING *;


-- name: GetTeachingAssignment :one
SELECT *
FROM teaching_assignments
WHERE id = $1 AND school_id = sqlc.arg(school_id)
LIMIT 1;


-- name: GetAllTeachingAssignments :many
SELECT *
FROM teaching_assignments
WHERE school_id = sqlc.arg(school_id)
ORDER BY created_at DESC;


-- name: GetTeachingAssignmentsByTeacher :many
SELECT *
FROM teaching_assignments
WHERE teacher_id = $1 AND school_id = sqlc.arg(school_id)
ORDER BY created_at DESC;


-- name: GetTeachingAssignmentsByClass :many
SELECT *
FROM teaching_assignments
WHERE class_id = $1 AND school_id = sqlc.arg(school_id)
ORDER BY created_at DESC;


-- name: GetTeachingAssignmentsByUnit :many
SELECT *
FROM teaching_assignments
WHERE unit_id = $1 AND school_id = sqlc.arg(school_id)
ORDER BY created_at DESC;


-- name: DeleteTeachingAssignment :exec
DELETE FROM teaching_assignments
WHERE id = $1 AND school_id = sqlc.arg(school_id);
