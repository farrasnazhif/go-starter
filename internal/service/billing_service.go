package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/farrasnazhif/go-starter/internal/dodo"
	"github.com/farrasnazhif/go-starter/internal/dto/response"
	"github.com/farrasnazhif/go-starter/internal/entity"
	"github.com/farrasnazhif/go-starter/internal/repository"
)

const (
	freeCredits = 1
	proCredits  = 40
)

type BillingService interface {
	CreateSubscription(ctx context.Context, userID string) (*response.Subscription, error)
	CancelSubscription(ctx context.Context, userID, reason string) error
	HandleWebhook(ctx context.Context, headers http.Header, body json.RawMessage) error
}

type billingService struct {
	billingRepo repository.BillingRepository
	userRepo    repository.UserRepository
	dodo        dodo.Client
}

func NewBillingService(billingRepo repository.BillingRepository, userRepo repository.UserRepository, dodo dodo.Client) BillingService {
	return &billingService{billingRepo: billingRepo, userRepo: userRepo, dodo: dodo}
}

func (s *billingService) CreateSubscription(ctx context.Context, userID string) (*response.Subscription, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	// A second subscription would replace the first ID here while both keep charging.
	if user.SubscriptionID != "" {
		return nil, entity.ErrAlreadySubscribed
	}

	checkout, err := s.dodo.CreateCheckout(ctx, user)
	if err != nil {
		return nil, err
	}
	return &response.Subscription{
		SessionID:   checkout.SessionID,
		CheckoutURL: checkout.URL,
	}, nil
}

func (s *billingService) CancelSubscription(ctx context.Context, userID, reason string) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	// A cancelled status with an ID means the cancellation is already scheduled.
	if user.SubscriptionID == "" || user.SubscriptionStatus == "cancelled" {
		return nil
	}

	// Without paid time left (on hold, paused or past due) there is nothing to wait for.
	paid := user.Role == "pro" && user.ExpiredAt.Time.After(time.Now())
	if err := s.dodo.CancelSubscription(ctx, user.SubscriptionID, reason, paid); err != nil {
		return err
	}
	if paid {
		// Pro stays until Dodo sends subscription.cancelled at the end of the period.
		return s.billingRepo.CancelAutoRenewal(ctx, userID)
	}

	return s.billingRepo.ApplySubscription(ctx, userID, "free", freeCredits, "", "cancelled", nil)
}

// HandleWebhook syncs on the subscription status, not the event type: Dodo always
// sends the latest state, so late, repeated or out-of-order events are harmless.
func (s *billingService) HandleWebhook(ctx context.Context, headers http.Header, body json.RawMessage) error {
	if err := s.dodo.VerifyWebhook(headers, body); err != nil {
		return err
	}

	var event struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return err
	}
	if !strings.HasPrefix(event.Type, "subscription.") {
		return nil
	}

	var sub struct {
		ID              string         `json:"subscription_id"`
		Status          string         `json:"status"`
		CancelScheduled bool           `json:"cancel_at_next_billing_date"`
		NextBillingDate time.Time      `json:"next_billing_date"`
		Metadata        map[string]any `json:"metadata"`
	}
	if err := json.Unmarshal(event.Data, &sub); err != nil {
		return err
	}

	switch sub.Status {
	case "active":
		userID, _ := sub.Metadata["user_id"].(string)
		if userID == "" {
			log.Printf("ignoring dodo subscription %s: no user_id in metadata", sub.ID)
			return nil
		}
		status := "active"
		if sub.CancelScheduled {
			status = "cancelled"
		}
		return s.billingRepo.ApplySubscription(ctx, userID, "pro", proCredits, sub.ID, status, &sub.NextBillingDate)

	case "on_hold", "paused":
		return s.billingRepo.HoldSubscription(ctx, sub.ID, sub.Status)

	case "cancelled", "expired":
		user, err := s.billingRepo.GetBySubscriptionID(ctx, sub.ID)
		if errors.Is(err, entity.ErrNotFound) {
			return nil // already downgraded by CancelSubscription
		}
		if err != nil {
			return err
		}
		return s.billingRepo.ApplySubscription(ctx, user.ID, "free", freeCredits, "", sub.Status, nil)
	}

	return nil
}
