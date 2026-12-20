-- name: CreateUser :one
insert into users(name,phone_number,password_hash,role)values($1,$2,$3,$4)
returning *;


-- name: GetUserByPhone :one
select * from users where phone_number=$1;

-- name: GetAllUsers :many
select * from users;

-- name: GetStudentByUserID :one
SELECT *
FROM students
WHERE user_id = $1;

-- name: GetStudentByAdminNumber :one
SELECT *
FROM students
WHERE admission_number = $1;

-- name: GetUser :one
SELECT *
FROM users
WHERE id = $1;
