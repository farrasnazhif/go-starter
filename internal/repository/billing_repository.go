package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/farrasnazhif/go-starter/internal/entity"
)

type BillingRepository interface {
	ApplySubscription(ctx context.Context, userID, role string, credits int, subscriptionID, status string, expiresAt *time.Time) error
	HoldSubscription(ctx context.Context, subscriptionID, status string) error
	CancelAutoRenewal(ctx context.Context, userID string) error
	GetBySubscriptionID(ctx context.Context, subscriptionID string) (*entity.User, error)
	ConsumeCredit(ctx context.Context, userID string) error
	AddCredits(ctx context.Context, userID string, credits int) error
}

type billingRepository struct {
	db *sql.DB
}

func NewBillingRepository(db *sql.DB) BillingRepository {
	return &billingRepository{db: db}
}

func (r *billingRepository) ApplySubscription(ctx context.Context, userID, role string, credits int, subscriptionID, status string, expiresAt *time.Time) error {
	// A repeated event for the same paid period must not refill spent credits.
	query := `UPDATE users
		SET role = $1::text,
			credits = CASE WHEN subscription_id = $3 AND expired_at = $6::timestamptz(0) THEN credits ELSE $2 END,
			subscription_id = NULLIF($3, ''), subscription_status = $4,
			subscription_created_at = CASE WHEN $1 = 'free' THEN NULL WHEN subscription_id = $3 THEN subscription_created_at ELSE NOW() END,
			expired_at = $6::timestamptz(0)
		WHERE id = $5`

	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	res, err := r.db.ExecContext(ctx, query, role, credits, subscriptionID, status, userID, expiresAt)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return entity.ErrNotFound
	}
	return nil
}

// HoldSubscription removes pro access but keeps the subscription and its credits, so it can resume.
func (r *billingRepository) HoldSubscription(ctx context.Context, subscriptionID, status string) error {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	_, err := r.db.ExecContext(ctx, `UPDATE users SET role = 'free', subscription_status = $1 WHERE subscription_id = $2`, status, subscriptionID)
	return err
}

func (r *billingRepository) CancelAutoRenewal(ctx context.Context, userID string) error {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	_, err := r.db.ExecContext(ctx, `UPDATE users SET subscription_status = 'cancelled' WHERE id = $1`, userID)
	return err
}

func (r *billingRepository) GetBySubscriptionID(ctx context.Context, subscriptionID string) (*entity.User, error) {
	query := `SELECT id, email, username, created_at, subscription_created_at, expired_at, is_active, role, credits, subscription_status, COALESCE(subscription_id, '')
		FROM users WHERE subscription_id = $1`

	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var user entity.User
	err := r.db.QueryRowContext(ctx, query, subscriptionID).Scan(
		&user.ID, &user.Email, &user.Username, &user.CreatedAt,
		&user.SubscriptionCreatedAt, &user.ExpiredAt,
		&user.IsActive, &user.Role, &user.Credits, &user.SubscriptionStatus, &user.SubscriptionID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, entity.ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *billingRepository) ConsumeCredit(ctx context.Context, userID string) error {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	res, err := r.db.ExecContext(ctx, `UPDATE users SET credits = credits - 1 WHERE id = $1 AND credits > 0`, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return entity.ErrInsufficientCredits
	}
	return nil
}

func (r *billingRepository) AddCredits(ctx context.Context, userID string, credits int) error {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	res, err := r.db.ExecContext(ctx, `UPDATE users SET credits = credits + $1 WHERE id = $2`, credits, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return entity.ErrNotFound
	}
	return nil
}
