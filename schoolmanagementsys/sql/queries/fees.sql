-- ============================================
-- FEE STRUCTURES
-- ============================================
-- name: CreateFeeStructure :one

INSERT INTO fee_structures (
    class_id,
    term_id,
    name
)
SELECT
    $1,
    $2,
    c.name || ' ' || t.name || ' Fees'
FROM classes c
CROSS JOIN terms t
WHERE c.id = $1
  AND t.id = $2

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
ORDER BY c.name, t.year, t.name;


-- name: GetFeeStructure :one
SELECT *
FROM fee_structures
WHERE id = $1;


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
    GROUP BY
        s.id,
        u.name,
        s.admission_number,
        s.class_id,
        c.name,
        sfa.id,
        sfa.amount_due
)
SELECT
    student_id AS id,
    student_name,
    admission_number,
    class_name,
    COALESCE(SUM(amount_due), 0)::numeric AS total_fees,
    COALESCE(SUM(amount_paid), 0)::numeric AS amount_paid,
    (
        COALESCE(SUM(amount_due), 0) -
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
WHERE id = $1
RETURNING *;


-- name: RecordAdminPayment :one
INSERT INTO payments (
    student_fee_account_id,
    amount,
    method,
    status,
    transaction_reference,
    phone_number,
    completed_at
)
VALUES (
    sqlc.arg(student_fee_account_id),
    sqlc.arg(amount),
    sqlc.arg(method),
    'completed',
    sqlc.narg(transaction_reference),
    sqlc.narg(phone_number),
    NOW()
)
RETURNING *;

-- name: DeleteFeeStructure :exec
DELETE FROM fee_structures
WHERE id = $1;


-- ============================================
-- FEE STRUCTURE ITEMS
-- ============================================

-- name: CreateFeeStructureItem :one
INSERT INTO fee_structure_items (
    fee_structure_id,
    code,
    description,
    amount
)
VALUES (
    $1,
    $2,
    $3,
    $4
)
RETURNING *;


-- name: GetFeeStructureItems :many
SELECT *
FROM fee_structure_items
WHERE fee_structure_id = $1
ORDER BY created_at ASC;


-- name: GetFeeStructureItem :one
SELECT *
FROM fee_structure_items
WHERE id = $1;


-- name: UpdateFeeStructureItem :one
UPDATE fee_structure_items
SET
    code = $2,
    description = $3,
    amount = $4
WHERE id = $1
RETURNING *;


-- name: DeleteFeeStructureItem :exec
DELETE FROM fee_structure_items
WHERE id = $1;


-- ============================================
-- STUDENT FEE ACCOUNTS
-- ============================================



-- name: CreateStudentFeeAccount :one
INSERT INTO student_fee_accounts (
    student_id,
    fee_structure_id,
    amount_due
)
SELECT
    $1,
    fs.id,
    COALESCE(SUM(fsi.amount), 0)::numeric
FROM fee_structures fs
LEFT JOIN fee_structure_items fsi
    ON fsi.fee_structure_id = fs.id
WHERE fs.id = $2
GROUP BY fs.id
RETURNING id, student_id, fee_structure_id, amount_due, created_at;


-- name: CreateStudentFeeAccountsBulk :many
INSERT INTO student_fee_accounts (
    student_id,
    fee_structure_id,
    amount_due
)
SELECT
    s.id,
    fs.id,
    COALESCE(SUM(fsi.amount), 0)::numeric
FROM students s
JOIN fee_structures fs
    ON fs.id = sqlc.arg(fee_structure_id)::uuid
LEFT JOIN fee_structure_items fsi
    ON fsi.fee_structure_id = fs.id
WHERE s.class_id = fs.class_id
  AND s.status = 'active'
GROUP BY s.id, fs.id
ON CONFLICT (student_id, fee_structure_id) DO NOTHING
RETURNING *;


-- name: GetStudentFeeAccount :one
SELECT *
FROM student_fee_accounts
WHERE id = $1;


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
ORDER BY sfa.created_at DESC;

-- name: UpdateStudentFeeAccount :one
UPDATE student_fee_accounts
SET
    amount_due = $2
WHERE id = $1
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
    phone_number
)
VALUES (
    $1,
    $2,
    $3,
    'pending',
    $4,
    $5
)
RETURNING *;


-- name: GetPayment :one
SELECT *
FROM payments
WHERE id = $1;


-- name: GetStudentPayments :many
SELECT p.*
FROM payments p
JOIN student_fee_accounts sfa
    ON sfa.id = p.student_fee_account_id
WHERE sfa.student_id = $1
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
WHERE id = $1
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
        sfa.amount_due -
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

GROUP BY
    sfa.id,
    sfa.student_id,
    sfa.fee_structure_id,
    sfa.amount_due

ORDER BY sfa.created_at DESC;
-- name: GetActiveTermID :one
SELECT id
FROM terms
WHERE status = 'active'
LIMIT 1;

-- name: GetFeeStructureForClassAndTerm :one
SELECT id
FROM fee_structures
WHERE class_id = $1
  AND term_id = $2
LIMIT 1;