-- +goose Up

-- Indexes for hot read paths: student search, marks review/results,
-- fee balances, recent payments and platform billing.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Fast name / admission number search (ILIKE '%term%').
CREATE INDEX IF NOT EXISTS users_name_trgm_idx
    ON users USING gin (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS students_admission_trgm_idx
    ON students USING gin (admission_number gin_trgm_ops);

-- Student listing ordered by newest first per school.
CREATE INDEX IF NOT EXISTS students_school_created_idx
    ON students(school_id, created_at DESC, id);

-- Active term lookup and term ordering.
CREATE INDEX IF NOT EXISTS terms_school_status_start_idx
    ON terms(school_id, status, start_date DESC);

-- Marks: student results, class review and admin mark list.
CREATE INDEX IF NOT EXISTS marks_student_term_status_idx
    ON marks(student_id, term_id, status);
CREATE INDEX IF NOT EXISTS marks_student_status_idx
    ON marks(student_id, status);
CREATE INDEX IF NOT EXISTS marks_school_submitted_idx
    ON marks(school_id, submitted_at DESC);

-- Payments: recent payments, fee summaries and balances.
CREATE INDEX IF NOT EXISTS payments_school_status_created_idx
    ON payments(school_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS payments_account_status_idx
    ON payments(student_fee_account_id, status);

-- Platform billing: payments per invoice and revenue reports.
CREATE INDEX IF NOT EXISTS platform_payments_invoice_status_idx
    ON platform_payments(invoice_id, status) WHERE invoice_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS platform_payments_status_paid_idx
    ON platform_payments(status, paid_at DESC);

-- +goose Down

DROP INDEX IF EXISTS platform_payments_status_paid_idx;
DROP INDEX IF EXISTS platform_payments_invoice_status_idx;
DROP INDEX IF EXISTS payments_account_status_idx;
DROP INDEX IF EXISTS payments_school_status_created_idx;
DROP INDEX IF EXISTS marks_school_submitted_idx;
DROP INDEX IF EXISTS marks_student_status_idx;
DROP INDEX IF EXISTS marks_student_term_status_idx;
DROP INDEX IF EXISTS terms_school_status_start_idx;
DROP INDEX IF EXISTS students_school_created_idx;
DROP INDEX IF EXISTS students_admission_trgm_idx;
DROP INDEX IF EXISTS users_name_trgm_idx;
