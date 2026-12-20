-- +goose Up
CREATE TABLE mpesa_payment_attempts (
    payment_id UUID PRIMARY KEY REFERENCES payments(id) ON DELETE RESTRICT,
    checkout_request_id TEXT NOT NULL UNIQUE,
    merchant_request_id TEXT NOT NULL,
    result_code INTEGER,
    result_description TEXT,
    receipt_number TEXT UNIQUE,
    callback_received_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX mpesa_payment_attempts_created_at_idx ON mpesa_payment_attempts(created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS mpesa_payment_attempts;
