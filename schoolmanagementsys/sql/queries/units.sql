-- name: CreateUnit :one
insert into units(name) values($1)
returning *;

-- name: GetAllUnits :many
select * FROM units;

-- name: UpdateUnit :one
update units 
set name =$2
where id=$1
returning *;

-- name: DeleteUnit :exec
Delete from units where id=$1;

-- name: AssignAllClassUnitsToStudent :exec
INSERT INTO student_units (
    student_id,
    unit_id
)
SELECT
    s.id,
    u.id
FROM students s
JOIN units u ON u.class_id = s.class_id
WHERE s.id = $1
ON CONFLICT (student_id, unit_id) DO NOTHING;

-- name: GetStudentsInMyAssignedUnit :many
SELECT DISTINCT
    s.id,
    s.admission_number,
    u.name AS student_name,
    s.class_id,
    su.unit_id
FROM teaching_assignments ta
JOIN teachers t
    ON t.id = ta.teacher_id
JOIN student_units su
    ON su.unit_id = ta.unit_id
JOIN students s
    ON s.id = su.student_id
   AND s.class_id = ta.class_id
JOIN users u
    ON u.id = s.user_id
WHERE t.user_id = $1
  AND ta.unit_id = $2
ORDER BY u.name;