-- name: CreateMarkForTeacher :one
INSERT INTO marks (
    student_id,
    teaching_assignment_id,
    term_id,
    score,
    status,
    school_id
)
SELECT
    s.id,
    ta.id,
    sqlc.arg(term_id),
    sqlc.arg(score),
    'pending',
    ta.school_id
FROM teaching_assignments ta
JOIN students s
    ON s.id = sqlc.arg(student_id)
   AND s.school_id = ta.school_id
JOIN terms te
    ON te.id = sqlc.arg(term_id)
   AND te.school_id = ta.school_id
WHERE ta.teacher_id = sqlc.arg(teacher_id)
  AND ta.unit_id = sqlc.arg(unit_id)
  AND ta.school_id = sqlc.arg(school_id)
  AND s.class_id = ta.class_id
ON CONFLICT (student_id, teaching_assignment_id, term_id)
DO UPDATE SET
    score = EXCLUDED.score,
    status = 'pending',
    submitted_at = NOW(),
    approved_at = NULL,
    approved_by = NULL
WHERE marks.status = 'rejected'
RETURNING *;

-- name: GetAllMarks :many
SELECT
    m.id,
    m.student_id,
    u.name AS student_name,
    un.name AS unit_name,
    t.name AS term_name,
    m.teaching_assignment_id,
    m.term_id,
    m.score,
    m.status,
    m.submitted_at,
    m.approved_at,
    m.approved_by
FROM marks m
JOIN students s ON m.student_id = s.id
JOIN users u ON s.user_id = u.id
JOIN teaching_assignments ta ON m.teaching_assignment_id = ta.id
JOIN units un ON ta.unit_id = un.id
JOIN terms t ON m.term_id = t.id
WHERE m.school_id = sqlc.arg(school_id)
ORDER BY m.submitted_at DESC;

-- name: GetMark :one
SELECT *
FROM marks
WHERE id = $1 AND school_id = sqlc.arg(school_id)
LIMIT 1;

-- name: GetMarksByStudent :many
SELECT *
FROM marks
WHERE student_id = $1 AND school_id = sqlc.arg(school_id)
ORDER BY submitted_at DESC;


-- name: GetMarksByStudentAndTerm :many
SELECT *
FROM marks
WHERE student_id = $1
  AND term_id = $2
  AND school_id = sqlc.arg(school_id)
ORDER BY submitted_at DESC;


-- name: GetMarksByClass :many
SELECT m.*
FROM marks m
JOIN teaching_assignments ta
    ON m.teaching_assignment_id = ta.id
WHERE ta.class_id = $1
  AND m.school_id = sqlc.arg(school_id)
ORDER BY m.submitted_at DESC;


-- name: GetMarksByClassAndTerm :many
SELECT m.*
FROM marks m
JOIN teaching_assignments ta
    ON m.teaching_assignment_id = ta.id
WHERE ta.class_id = $1
  AND m.term_id = $2
  AND m.school_id = sqlc.arg(school_id)
ORDER BY m.submitted_at DESC;


-- name: GetMarksByTeachingAssignment :many
SELECT *
FROM marks
WHERE teaching_assignment_id = sqlc.arg(teaching_assignment_id)
  AND school_id = sqlc.arg(school_id)
ORDER BY submitted_at DESC;


-- name: GetMarksByTeachingAssignmentAndTerm :many
SELECT *
FROM marks
WHERE teaching_assignment_id = $1
  AND term_id = $2
  AND school_id = sqlc.arg(school_id)
ORDER BY submitted_at DESC;

-- name: UpdateMarkForTeacher :one
UPDATE marks AS m
SET score = sqlc.arg(score)
FROM teaching_assignments AS ta,
     teachers AS t,
     students AS s
WHERE m.id = sqlc.arg(mark_id)
  AND m.school_id = sqlc.arg(school_id)
  AND m.teaching_assignment_id = ta.id
  AND ta.teacher_id = t.id
  AND s.id = m.student_id
  AND ta.class_id = s.class_id
  AND t.user_id = sqlc.arg(user_id)
  AND m.status = 'pending'
RETURNING m.*;

-- name: UpdateMarkStatus :one
UPDATE marks
SET
    status = $2,
    approved_at = CASE
        WHEN $2 = 'approved' THEN NOW()
        ELSE NULL
    END,
    approved_by = CASE
        WHEN $2 = 'approved' THEN $3::uuid
        ELSE NULL
    END
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;


-- name: DeleteMark :exec
DELETE FROM marks
WHERE id = $1 AND school_id = sqlc.arg(school_id);

-- name: GetMyApprovedMarksByTerm :many
SELECT
    m.id,
    u.name AS unit_name,
    m.term_id,
    m.score,
    m.status
FROM marks m
JOIN teaching_assignments ta ON ta.id = m.teaching_assignment_id
JOIN units u ON u.id = ta.unit_id
JOIN students s ON s.id = m.student_id
WHERE s.user_id = $1
  AND m.term_id = $2
  AND s.school_id = sqlc.arg(school_id)
  AND m.school_id = sqlc.arg(school_id)
  AND m.status = 'approved'
ORDER BY u.name;
