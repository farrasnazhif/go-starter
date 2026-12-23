package repository

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/farrasnazhif/go-starter/internal/database"
	"github.com/farrasnazhif/go-starter/internal/entity"
)

// Needs a migrated, disposable database: TEST_DB_ADDR=postgres://... go test ./...
func TestRepositories(t *testing.T) {
	addr := os.Getenv("TEST_DB_ADDR")
	if addr == "" {
		t.Skip("TEST_DB_ADDR not set")
	}
	db, err := database.New(database.Config{Addr: addr, MaxOpenConns: 3, MaxIdleConns: 3, MaxIdleTime: "1m"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	users, otps, billing := NewUserRepository(db), NewOTPRepository(db), NewBillingRepository(db)

	user := &entity.User{Username: "repo-test", Email: "repo-test@example.com", PasswordHash: []byte("x")}
	if err := users.Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	defer users.Delete(ctx, user.ID)

	t.Run("duplicates map to domain errors", func(t *testing.T) {
		err := users.Create(ctx, &entity.User{Username: "other", Email: user.Email, PasswordHash: []byte("x")})
		if !errors.Is(err, entity.ErrDuplicateEmail) {
			t.Errorf("email: got %v", err)
		}
		err = users.Create(ctx, &entity.User{Username: user.Username, Email: "other@example.com", PasswordHash: []byte("x")})
		if !errors.Is(err, entity.ErrDuplicateUsername) {
			t.Errorf("username: got %v", err)
		}
	})

	t.Run("subscription lifecycle", func(t *testing.T) {
		period := time.Now().Add(30 * 24 * time.Hour)
		check := func(step, role string, credits int, subID string) {
			t.Helper()
			got, err := users.GetByID(ctx, user.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Role != role || got.Credits != credits || got.SubscriptionID != subID {
				t.Errorf("%s: got %s/%d/%q, want %s/%d/%q", step, got.Role, got.Credits, got.SubscriptionID, role, credits, subID)
			}
		}
		if err := billing.ApplySubscription(ctx, user.ID, "pro", 40, "sub_repo_test", "active", &period); err != nil {
			t.Fatal(err)
		}
		check("activated", "pro", 40, "sub_repo_test")

		if err := billing.ConsumeCredit(ctx, user.ID); err != nil {
			t.Fatal(err)
		}
		if err := billing.HoldSubscription(ctx, "sub_repo_test", "paused"); err != nil {
			t.Fatal(err)
		}
		check("paused", "free", 39, "sub_repo_test")

		if err := billing.ApplySubscription(ctx, user.ID, "pro", 40, "sub_repo_test", "active", &period); err != nil {
			t.Fatal(err)
		}
		check("same period does not refill", "pro", 39, "sub_repo_test")

		next := period.AddDate(0, 1, 0)
		if err := billing.ApplySubscription(ctx, user.ID, "pro", 40, "sub_repo_test", "active", &next); err != nil {
			t.Fatal(err)
		}
		check("renewed", "pro", 40, "sub_repo_test")

		if err := billing.ApplySubscription(ctx, user.ID, "free", 1, "", "cancelled", nil); err != nil {
			t.Fatal(err)
		}
		check("cancelled", "free", 1, "")
	})

	t.Run("otp is single use", func(t *testing.T) {
		otp, err := otps.Create(ctx, user.Email, entity.OTPPurposeRegistration, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		defer otps.Delete(ctx, otp.ID)
		if _, err := otps.Verify(ctx, user.Email, otp.Code, otp.Purpose); err != nil {
			t.Fatal(err)
		}
		if _, err := otps.Verify(ctx, user.Email, otp.Code, otp.Purpose); !errors.Is(err, entity.ErrNotFound) {
			t.Errorf("reuse: got %v", err)
		}
	})

	t.Run("otp stops working after too many wrong codes", func(t *testing.T) {
		otp, err := otps.Create(ctx, user.Email, entity.OTPPurposeRegistration, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		defer otps.Delete(ctx, otp.ID)
		for range maxOTPAttempts {
			if _, err := otps.Verify(ctx, user.Email, "wrong", otp.Purpose); !errors.Is(err, entity.ErrNotFound) {
				t.Fatalf("wrong code: got %v", err)
			}
		}
		if _, err := otps.Verify(ctx, user.Email, otp.Code, otp.Purpose); !errors.Is(err, entity.ErrNotFound) {
			t.Errorf("right code after %d wrong ones: got %v", maxOTPAttempts, err)
		}
	})
}
