-- name: CreateUser :one
insert into users(name,phone_number,password_hash,role,school_id)values($1,$2,$3,$4,sqlc.arg(school_id))
returning *;

-- name: GetUserByPhone :one
select * from users where phone_number=sqlc.arg(phone_number) and school_id=sqlc.arg(school_id);

-- name: GetAllUsers :many
select * from users where school_id=sqlc.arg(school_id);

-- name: GetStudentByUserID :one
SELECT *
FROM students
WHERE user_id = $1 AND school_id = sqlc.arg(school_id);

-- name: GetStudentByAdminNumber :one
SELECT *
FROM students
WHERE admission_number = sqlc.arg(admission_number) AND school_id = sqlc.arg(school_id);

-- name: GetUser :one
SELECT *
FROM users
WHERE id = $1;
