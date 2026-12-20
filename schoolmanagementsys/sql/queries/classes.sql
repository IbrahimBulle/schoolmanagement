-- name: CreateClass :one
insert into classes(name,school_id) values($1,sqlc.arg(school_id))
returning *;

-- name: GetAllClasses :many
select * from classes where school_id=sqlc.arg(school_id) order by name;

-- name: UpdateClass :one
UPDATE classes
SET name = $2
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;

-- name: DeleteClass :one
Delete from classes where id=$1 and school_id=sqlc.arg(school_id)
returning *;

-- name: GetTeacherClassesByUserID :many
SELECT DISTINCT
    c.id,
    c.name
FROM teaching_assignments ta
JOIN teachers t ON t.id = ta.teacher_id
JOIN classes c ON c.id = ta.class_id
WHERE t.user_id = $1
  AND ta.school_id = sqlc.arg(school_id)
ORDER BY c.name;

-- name: GetStudentsInMyAssignedClass :many
SELECT
    s.id,
    s.admission_number,
    u.name,
    s.class_id
FROM students s
JOIN users u ON u.id = s.user_id
WHERE s.class_id = $2
  AND s.school_id = sqlc.arg(school_id)
  AND EXISTS (
      SELECT 1
      FROM teaching_assignments ta
      JOIN teachers t ON t.id = ta.teacher_id
      WHERE ta.class_id = s.class_id
        AND t.user_id = $1
  )
ORDER BY u.name;
