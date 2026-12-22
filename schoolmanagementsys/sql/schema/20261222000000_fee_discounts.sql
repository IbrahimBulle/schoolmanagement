-- +goose Up

-- Per-student discounts on fee accounts. amount_due stays the full billed
-- amount; discount_amount is deducted when balances are calculated.
ALTER TABLE student_fee_accounts
    ADD COLUMN IF NOT EXISTS discount_amount NUMERIC(12,2) NOT NULL DEFAULT 0
        CHECK (discount_amount >= 0),
    ADD COLUMN IF NOT EXISTS discount_reason TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE student_fee_accounts
    DROP COLUMN IF EXISTS discount_reason,
    DROP COLUMN IF EXISTS discount_amount;
