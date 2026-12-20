-- +goose Up

-- Per-school M-Pesa (Daraja) settings, set by the school admin.
ALTER TABLE schools ADD COLUMN mpesa_base_url TEXT NOT NULL DEFAULT '';
ALTER TABLE schools ADD COLUMN mpesa_shortcode TEXT NOT NULL DEFAULT '';
ALTER TABLE schools ADD COLUMN mpesa_passkey TEXT NOT NULL DEFAULT '';
ALTER TABLE schools ADD COLUMN mpesa_consumer_key TEXT NOT NULL DEFAULT '';
ALTER TABLE schools ADD COLUMN mpesa_consumer_secret TEXT NOT NULL DEFAULT '';
ALTER TABLE schools ADD COLUMN mpesa_transaction_type TEXT NOT NULL DEFAULT '';

-- Platform (superadmin) M-Pesa settings for schools paying the platform.
CREATE TABLE platform_settings (
    id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    mpesa_base_url TEXT NOT NULL DEFAULT '',
    mpesa_shortcode TEXT NOT NULL DEFAULT '',
    mpesa_passkey TEXT NOT NULL DEFAULT '',
    mpesa_consumer_key TEXT NOT NULL DEFAULT '',
    mpesa_consumer_secret TEXT NOT NULL DEFAULT '',
    mpesa_callback_url TEXT NOT NULL DEFAULT '',
    mpesa_callback_token TEXT NOT NULL DEFAULT '',
    mpesa_transaction_type TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO platform_settings(id, mpesa_callback_token)
VALUES (TRUE, md5(random()::text || clock_timestamp()::text));

CREATE TABLE platform_mpesa_attempts (
    payment_id UUID PRIMARY KEY REFERENCES platform_payments(id) ON DELETE RESTRICT,
    checkout_request_id TEXT NOT NULL UNIQUE,
    merchant_request_id TEXT NOT NULL,
    result_code INTEGER,
    result_description TEXT,
    receipt_number TEXT UNIQUE,
    callback_received_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX platform_mpesa_attempts_created_at_idx ON platform_mpesa_attempts(created_at DESC);

ALTER TABLE platform_payments ADD COLUMN phone_number TEXT NOT NULL DEFAULT '';

-- Trial period is one week by default.
ALTER TABLE schools ALTER COLUMN subscription_started_at SET DEFAULT CURRENT_DATE;
ALTER TABLE schools ALTER COLUMN subscription_expires_at SET DEFAULT (CURRENT_DATE + 7);
UPDATE schools SET subscription_started_at = COALESCE(subscription_started_at, created_at::date)
WHERE subscription_status = 'trial';
UPDATE schools SET subscription_expires_at = COALESCE(subscription_expires_at, subscription_started_at + 7)
WHERE subscription_status = 'trial';

-- +goose Down

ALTER TABLE platform_payments DROP COLUMN IF EXISTS phone_number;
DROP TABLE IF EXISTS platform_mpesa_attempts;
DROP TABLE IF EXISTS platform_settings;
ALTER TABLE schools DROP COLUMN IF EXISTS mpesa_base_url;
ALTER TABLE schools DROP COLUMN IF EXISTS mpesa_shortcode;
ALTER TABLE schools DROP COLUMN IF EXISTS mpesa_passkey;
ALTER TABLE schools DROP COLUMN IF EXISTS mpesa_consumer_key;
ALTER TABLE schools DROP COLUMN IF EXISTS mpesa_consumer_secret;
ALTER TABLE schools DROP COLUMN IF EXISTS mpesa_transaction_type;
