-- ============================================
-- FEE STRUCTURES
-- ============================================
-- name: CreateFeeStructure :one
INSERT INTO fee_structures (
    class_id,
    term_id,
    name,
    school_id
)
SELECT
    $1,
    $2,
    c.name || ' ' || t.name || ' Fees',
    c.school_id
FROM classes c
CROSS JOIN terms t
WHERE c.id = $1
  AND t.id = $2
  AND c.school_id = sqlc.arg(school_id)
  AND t.school_id = sqlc.arg(school_id)
RETURNING *;


-- name: GetFeeStructures :many
SELECT
    fs.id,
    fs.name,
    fs.class_id,
    c.name AS class_name,
    fs.term_id,
    t.name AS term_name
FROM fee_structures fs
JOIN classes c ON c.id = fs.class_id
JOIN terms t ON t.id = fs.term_id
WHERE fs.school_id = sqlc.arg(school_id)
ORDER BY c.name, t.year, t.name;


-- name: GetFeeStructure :one
SELECT *
FROM fee_structures
WHERE id = $1 AND school_id = sqlc.arg(school_id);


-- name: GetClassFeeBalances :many
WITH account_balances AS (
    SELECT
        s.id AS student_id,
        u.name AS student_name,
        s.admission_number,
        s.class_id,
        c.name AS class_name,
        sfa.id AS account_id,
        sfa.amount_due,
        sfa.discount_amount,
        COALESCE(
            SUM(p.amount) FILTER (
                WHERE p.status = 'completed'
            ),
            0
        ) AS amount_paid
    FROM students s
    JOIN users u ON u.id = s.user_id
    LEFT JOIN classes c ON c.id = s.class_id
    LEFT JOIN student_fee_accounts sfa
        ON sfa.student_id = s.id
    LEFT JOIN payments p
        ON p.student_fee_account_id = sfa.id
    WHERE s.class_id = sqlc.arg(class_id)::uuid
      AND s.school_id = sqlc.arg(school_id)
    GROUP BY
        s.id,
        u.name,
        s.admission_number,
        s.class_id,
        c.name,
        sfa.id,
        sfa.amount_due,
        sfa.discount_amount
)
SELECT
    student_id AS id,
    student_name,
    admission_number,
    class_name,
    COALESCE(SUM(amount_due - discount_amount), 0)::numeric AS total_fees,
    COALESCE(SUM(amount_paid), 0)::numeric AS amount_paid,
    (
        COALESCE(SUM(amount_due - discount_amount), 0) -
        COALESCE(SUM(amount_paid), 0)
    )::numeric AS outstanding_balance
FROM account_balances
GROUP BY student_id, student_name, admission_number, class_name
ORDER BY student_name;

-- name: UpdateFeeStructure :one
UPDATE fee_structures
SET
    class_id = $2,
    term_id = $3,
    name = $4
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;


-- name: RecordAdminPayment :one
INSERT INTO payments (
    student_fee_account_id,
    amount,
    method,
    status,
    transaction_reference,
    phone_number,
    completed_at,
    school_id
)
VALUES (
    sqlc.arg(student_fee_account_id),
    sqlc.arg(amount),
    sqlc.arg(method),
    'completed',
    sqlc.narg(transaction_reference),
    sqlc.narg(phone_number),
    NOW(),
    sqlc.arg(school_id)
)
RETURNING *;

-- name: DeleteFeeStructure :exec
DELETE FROM fee_structures
WHERE id = $1 AND school_id = sqlc.arg(school_id);


-- ============================================
-- FEE STRUCTURE ITEMS
-- ============================================

-- name: CreateFeeStructureItem :one
INSERT INTO fee_structure_items (
    fee_structure_id,
    code,
    description,
    amount,
    school_id
)
SELECT $1, $2, $3, $4, fs.school_id
FROM fee_structures fs
WHERE fs.id = $1 AND fs.school_id = sqlc.arg(school_id)
RETURNING *;


-- name: GetFeeStructureItems :many
SELECT *
FROM fee_structure_items
WHERE fee_structure_id = $1 AND school_id = sqlc.arg(school_id)
ORDER BY created_at ASC;


-- name: GetFeeStructureItem :one
SELECT *
FROM fee_structure_items
WHERE id = $1 AND school_id = sqlc.arg(school_id);


-- name: UpdateFeeStructureItem :one
UPDATE fee_structure_items
SET
    code = $2,
    description = $3,
    amount = $4
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;


-- name: DeleteFeeStructureItem :exec
DELETE FROM fee_structure_items
WHERE id = $1 AND school_id = sqlc.arg(school_id);


-- ============================================
-- STUDENT FEE ACCOUNTS
-- ============================================

-- name: CreateStudentFeeAccount :one
INSERT INTO student_fee_accounts (
    student_id,
    fee_structure_id,
    amount_due,
    school_id
)
SELECT
    s.id,
    fs.id,
    COALESCE(SUM(fsi.amount), 0)::numeric,
    s.school_id
FROM students s
JOIN fee_structures fs ON fs.school_id = s.school_id
LEFT JOIN fee_structure_items fsi
    ON fsi.fee_structure_id = fs.id
WHERE s.id = sqlc.arg(student_id)
  AND fs.id = sqlc.arg(fee_structure_id)
  AND s.school_id = sqlc.arg(school_id)
GROUP BY s.id, fs.id
RETURNING id, student_id, fee_structure_id, amount_due, created_at;


-- name: CreateStudentFeeAccountsBulk :many
INSERT INTO student_fee_accounts (
    student_id,
    fee_structure_id,
    amount_due,
    school_id
)
SELECT
    s.id,
    fs.id,
    COALESCE(SUM(fsi.amount), 0)::numeric,
    s.school_id
FROM students s
JOIN fee_structures fs
    ON fs.id = sqlc.arg(fee_structure_id)::uuid
   AND fs.school_id = s.school_id
LEFT JOIN fee_structure_items fsi
    ON fsi.fee_structure_id = fs.id
WHERE s.class_id = fs.class_id
  AND s.status = 'active'
  AND s.school_id = sqlc.arg(school_id)
GROUP BY s.id, fs.id
ON CONFLICT (student_id, fee_structure_id) DO NOTHING
RETURNING *;


-- name: GetStudentFeeAccount :one
SELECT *
FROM student_fee_accounts
WHERE id = $1 AND school_id = sqlc.arg(school_id);


-- name: GetStudentFees :many
SELECT
    sfa.*,
    fs.name AS fee_structure_name,
    fs.class_id,
    fs.term_id
FROM student_fee_accounts sfa
JOIN fee_structures fs
    ON fs.id = sfa.fee_structure_id
WHERE sfa.student_id = $1
  AND sfa.school_id = sqlc.arg(school_id)
ORDER BY sfa.created_at DESC;

-- name: UpdateStudentFeeAccount :one
UPDATE student_fee_accounts
SET
    amount_due = $2
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;

-- ============================================
-- PAYMENTS
-- ============================================

-- name: CreatePayment :one
INSERT INTO payments (
    student_fee_account_id,
    amount,
    method,
    status,
    transaction_reference,
    phone_number,
    school_id
)
VALUES (
    $1,
    $2,
    $3,
    'pending',
    $4,
    $5,
    sqlc.arg(school_id)
)
RETURNING *;


-- name: GetPayment :one
SELECT *
FROM payments
WHERE id = $1 AND school_id = sqlc.arg(school_id);


-- name: GetStudentPayments :many
SELECT p.*
FROM payments p
JOIN student_fee_accounts sfa
    ON sfa.id = p.student_fee_account_id
WHERE sfa.student_id = $1
  AND p.school_id = sqlc.arg(school_id)
ORDER BY p.created_at DESC;


-- name: UpdatePaymentStatus :one
UPDATE payments
SET
    status = $2,
    completed_at = CASE
        WHEN $2 = 'completed'
        THEN NOW()
        ELSE completed_at
    END
WHERE id = $1 AND school_id = sqlc.arg(school_id)
RETURNING *;


-- ============================================
-- FEE SUMMARY
-- ============================================
-- name: GetStudentFeeSummary :many
SELECT
    sfa.id,
    sfa.student_id,
    sfa.fee_structure_id,
    sfa.amount_due,
    sfa.discount_amount,
    sfa.discount_reason,

    COALESCE(
        SUM(
            CASE
                WHEN p.status = 'completed'
                THEN p.amount
                ELSE 0
            END
        ),
        0
    )::numeric AS amount_paid,

    (
        sfa.amount_due - sfa.discount_amount -
        COALESCE(
            SUM(
                CASE
                    WHEN p.status = 'completed'
                    THEN p.amount
                    ELSE 0
                END
            ),
            0
        )
    )::numeric AS balance

FROM student_fee_accounts sfa

LEFT JOIN payments p
    ON p.student_fee_account_id = sfa.id

WHERE sfa.student_id = $1
  AND sfa.school_id = sqlc.arg(school_id)

GROUP BY
    sfa.id,
    sfa.student_id,
    sfa.fee_structure_id,
    sfa.amount_due,
    sfa.discount_amount,
    sfa.discount_reason

ORDER BY sfa.created_at DESC;
-- name: GetActiveTermID :one
SELECT id
FROM terms
WHERE status = 'active'
  AND school_id = sqlc.arg(school_id)
LIMIT 1;
-- name: GetFeeStructureForClassAndTerm :one
SELECT id
FROM fee_structures
WHERE class_id = $1
  AND term_id = $2
  AND school_id = sqlc.arg(school_id)
LIMIT 1;
