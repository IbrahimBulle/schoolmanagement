-- name: AssignStudentUnits :one
insert into student_units(student_id,unit_id) values($1,$2)
returning *;

-- name: GetStudentUnits :many
SELECT u.id, u.name
FROM units u
JOIN student_units su
    ON su.unit_id = u.id
WHERE su.student_id = $1;

-- name: DeleteStudentUnit :exec
DELETE FROM student_units
WHERE student_id = $1
  AND unit_id = $2;