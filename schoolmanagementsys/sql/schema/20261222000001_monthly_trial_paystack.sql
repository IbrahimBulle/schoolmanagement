-- +goose Up

-- Trial period is one month by default.
ALTER TABLE schools ALTER COLUMN subscription_started_at SET DEFAULT CURRENT_DATE;
ALTER TABLE schools ALTER COLUMN subscription_expires_at SET DEFAULT ((CURRENT_DATE + INTERVAL '1 month')::date);
UPDATE schools
SET subscription_expires_at = (subscription_started_at + INTERVAL '1 month')::date
WHERE subscription_status = 'trial'
  AND subscription_started_at IS NOT NULL
  AND subscription_expires_at = (subscription_started_at + 7);

-- Platform Paystack settings (public and secret keys), set by the superadmin.
ALTER TABLE platform_settings ADD COLUMN paystack_public_key TEXT NOT NULL DEFAULT '';
ALTER TABLE platform_settings ADD COLUMN paystack_secret_key TEXT NOT NULL DEFAULT '';

-- Platform payments can use Paystack.
ALTER TABLE platform_payments DROP CONSTRAINT IF EXISTS platform_payments_method_check;
ALTER TABLE platform_payments ADD CONSTRAINT platform_payments_method_check
    CHECK (method IN ('cash', 'bank', 'mpesa', 'paystack', 'other'));

-- +goose Down

ALTER TABLE platform_payments DROP CONSTRAINT IF EXISTS platform_payments_method_check;
ALTER TABLE platform_payments ADD CONSTRAINT platform_payments_method_check
    CHECK (method IN ('cash', 'bank', 'mpesa', 'other'));
ALTER TABLE platform_settings DROP COLUMN IF EXISTS paystack_secret_key;
ALTER TABLE platform_settings DROP COLUMN IF EXISTS paystack_public_key;
ALTER TABLE schools ALTER COLUMN subscription_expires_at SET DEFAULT (CURRENT_DATE + 7);
UPDATE schools
SET subscription_expires_at = (subscription_started_at + 7)
WHERE subscription_status = 'trial'
  AND subscription_started_at IS NOT NULL
  AND subscription_expires_at = (subscription_started_at + INTERVAL '1 month')::date;
