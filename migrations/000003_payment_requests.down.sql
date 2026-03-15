ALTER TABLE subscriptions
    DROP COLUMN IF EXISTS activated_at,
    DROP COLUMN IF EXISTS deactivated_at;

DROP TABLE IF EXISTS payment_requests;
