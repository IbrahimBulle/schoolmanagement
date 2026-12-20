-- +goose Up

CREATE INDEX IF NOT EXISTS students_class_status_idx
    ON students(class_id, status);

CREATE INDEX IF NOT EXISTS students_created_at_id_idx
    ON students(created_at DESC, id);

CREATE INDEX IF NOT EXISTS payments_account_created_at_idx
    ON payments(student_fee_account_id, created_at DESC);

CREATE INDEX IF NOT EXISTS student_fee_account_items_account_order_idx
    ON student_fee_account_items(student_fee_account_id, created_at, id);

CREATE INDEX IF NOT EXISTS marks_assignment_term_status_idx
    ON marks(teaching_assignment_id, term_id, status);

-- +goose Down

DROP INDEX IF EXISTS marks_assignment_term_status_idx;
DROP INDEX IF EXISTS student_fee_account_items_account_order_idx;
DROP INDEX IF EXISTS payments_account_created_at_idx;
DROP INDEX IF EXISTS students_created_at_id_idx;
DROP INDEX IF EXISTS students_class_status_idx;
