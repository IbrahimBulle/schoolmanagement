-- name: CreateStudent :one
insert into students(user_id,class_id,parent_phone_number,status,school_id) values($1,$2,$3,$4,sqlc.arg(school_id))
returning *;

-- name: GetAllStudents :many
SELECT
    s.id,
    s.user_id,
    u.name AS student_name,
    s.class_id,
    c.name AS class_name,
    s.admission_number,
    s.parent_phone_number,
    s.status,
    s.created_at
FROM students s
JOIN users u ON s.user_id = u.id
LEFT JOIN classes c ON s.class_id = c.id
WHERE s.school_id = sqlc.arg(school_id)
ORDER BY s.created_at DESC;

-- name: GetStudent :one
select * from students where id=$1 and school_id=sqlc.arg(school_id);

-- name: UpdateStudent :one
UPDATE students
SET class_id = $2,
status=$3
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;


-- name: SearchStudentsByClass :many
SELECT
    s.id,
    s.admission_number,
    u.name AS student_name,
    s.class_id
FROM students s
JOIN users u ON u.id = s.user_id
WHERE s.class_id = sqlc.arg(class_id)
  AND s.school_id = sqlc.arg(school_id)
  AND (
      u.name ILIKE '%' || sqlc.arg(search)::text || '%'
      OR s.admission_number ILIKE '%' || sqlc.arg(search)::text || '%'
  )
ORDER BY u.name
LIMIT 20;
