ALTER INDEX idx_users_subscription_id RENAME TO idx_users_paypal_subscription_id;
ALTER TABLE users RENAME COLUMN subscription_id TO paypal_subscription_id;
