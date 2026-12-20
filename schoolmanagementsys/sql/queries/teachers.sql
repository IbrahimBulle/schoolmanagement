-- name: CreateTeacher :one
insert into teachers(user_id,employee_number,status,school_id)values($1,$2,$3,sqlc.arg(school_id))
returning *;

-- name: GetAllTeachers :many
SELECT
    t.id,
    t.user_id,
    u.name AS teacher_name,
    COALESCE(u.phone_number, '') AS phone_number,
    t.employee_number,
    t.status,
    t.created_at
FROM teachers t
JOIN users u ON t.user_id = u.id
WHERE t.school_id = sqlc.arg(school_id)
ORDER BY t.created_at DESC;
-- name: GetTeacher :one
select * from teachers where id=$1 and school_id=sqlc.arg(school_id);

-- name: GetTeacherByUserID :one
SELECT *
FROM teachers
WHERE user_id = $1;

-- name: UpdateTeacher :one
UPDATE teachers
SET status = $2
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;
