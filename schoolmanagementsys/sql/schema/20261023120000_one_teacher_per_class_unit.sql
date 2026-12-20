-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conrelid = 'teaching_assignments'::regclass
          AND conname = 'teaching_assignments_class_id_unit_id_key'
    ) THEN
        ALTER TABLE teaching_assignments
            ADD CONSTRAINT teaching_assignments_class_id_unit_id_key
            UNIQUE (class_id, unit_id);
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE teaching_assignments
    DROP CONSTRAINT IF EXISTS teaching_assignments_class_id_unit_id_key;