-- name: AssignStudentUnits :one
insert into student_units(student_id,unit_id,school_id)
select s.id, u.id, s.school_id
from students s join units u on u.id = sqlc.arg(unit_id) and u.school_id = s.school_id
where s.id = sqlc.arg(student_id) and s.school_id = sqlc.arg(school_id)
returning *;

-- name: GetStudentUnits :many
SELECT u.id, u.name
FROM units u
JOIN student_units su
    ON su.unit_id = u.id
WHERE su.student_id = $1
  AND su.school_id = sqlc.arg(school_id);

-- name: DeleteStudentUnit :exec
DELETE FROM student_units
WHERE student_id = $1
  AND unit_id = $2
  AND school_id = sqlc.arg(school_id);
