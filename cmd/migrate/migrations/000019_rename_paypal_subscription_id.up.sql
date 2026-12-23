ALTER TABLE users RENAME COLUMN paypal_subscription_id TO subscription_id;
ALTER INDEX idx_users_paypal_subscription_id RENAME TO idx_users_subscription_id;
