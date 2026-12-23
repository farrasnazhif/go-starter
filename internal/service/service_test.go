package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/farrasnazhif/go-starter/internal/dodo"
	"github.com/farrasnazhif/go-starter/internal/dto/request"
	"github.com/farrasnazhif/go-starter/internal/entity"
	"github.com/farrasnazhif/go-starter/internal/repository"
)

// Embedding the interfaces means any call a test does not expect panics.
type fakeUsers struct {
	repository.UserRepository
	user *entity.User
}

func (f fakeUsers) GetByEmail(context.Context, string) (*entity.User, error) { return f.user, nil }

type fakeOTPs struct{ repository.OTPRepository }

func (fakeOTPs) Create(context.Context, string, entity.OTPPurpose, time.Duration) (*entity.OTPCode, error) {
	return &entity.OTPCode{Code: "123456"}, nil
}

type fakeMailer struct{ sent int }

func (f *fakeMailer) Send(string, string, string, any, bool) error { f.sent++; return nil }

func (f fakeUsers) GetByID(context.Context, string) (*entity.User, error) { return f.user, nil }

type fakeBilling struct {
	repository.BillingRepository
	calls []string
}

func (f *fakeBilling) GetBySubscriptionID(_ context.Context, id string) (*entity.User, error) {
	if id == "sub_1" {
		return &entity.User{ID: "u1"}, nil
	}
	return nil, entity.ErrNotFound
}

func (f *fakeBilling) ApplySubscription(_ context.Context, userID, role string, _ int, subID, status string, _ *time.Time) error {
	f.calls = append(f.calls, strings.Join([]string{userID, role, subID, status}, "|"))
	return nil
}

func (f *fakeBilling) HoldSubscription(_ context.Context, subID, status string) error {
	f.calls = append(f.calls, "hold|"+subID+"|"+status)
	return nil
}

type fakeDodo struct{ dodo.Client }

func (fakeDodo) VerifyWebhook(http.Header, []byte) error { return nil }

func TestSendOTP(t *testing.T) {
	for _, active := range []bool{false, true} {
		m := &fakeMailer{}
		svc := NewAuthService(fakeUsers{user: &entity.User{IsActive: active}}, fakeOTPs{}, m, "secret", "test")
		_, err := svc.SendOTP(context.Background(), request.SendOTP{Email: "a@example.com"})
		if wantSent := !active; (m.sent == 1) != wantSent || (err == nil) != wantSent {
			t.Errorf("active=%v: sent=%d err=%v", active, m.sent, err)
		}
	}
}

func TestHandleWebhook(t *testing.T) {
	tests := map[string]struct{ body, want string }{
		"active grants pro": {
			`{"type":"subscription.active","data":{"subscription_id":"sub_1","status":"active","next_billing_date":"2027-01-23T00:00:00Z","metadata":{"user_id":"u1"}}}`, "u1|pro|sub_1|active"},
		"late active event for a cancelled subscription does not grant pro": {
			`{"type":"subscription.active","data":{"subscription_id":"sub_1","status":"cancelled","metadata":{"user_id":"u1"}}}`, "u1|free||cancelled"},
		"active without our metadata is ignored": {
			`{"type":"subscription.active","data":{"subscription_id":"sub_x","status":"active","metadata":{}}}`, ""},
		"on hold removes access": {
			`{"type":"subscription.on_hold","data":{"subscription_id":"sub_1","status":"on_hold"}}`, "hold|sub_1|on_hold"},
		"past due keeps access": {
			`{"type":"subscription.past_due","data":{"subscription_id":"sub_1","status":"past_due"}}`, ""},
		"cancel already applied by the API is acknowledged": {
			`{"type":"subscription.cancelled","data":{"subscription_id":"sub_gone","status":"cancelled"}}`, ""},
		"other events are ignored": {
			`{"type":"payment.succeeded","data":{"subscription_id":"sub_1","status":"active"}}`, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			b := &fakeBilling{}
			if err := NewBillingService(b, nil, fakeDodo{}).HandleWebhook(context.Background(), nil, []byte(tt.body)); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(b.calls, ","); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCreateSubscriptionRejectsSecondSubscription(t *testing.T) {
	users := fakeUsers{user: &entity.User{ID: "u1", SubscriptionID: "sub_1"}}
	_, err := NewBillingService(nil, users, fakeDodo{}).CreateSubscription(context.Background(), "u1")
	if !errors.Is(err, entity.ErrAlreadySubscribed) {
		t.Errorf("got %v", err)
	}
}

func TestJWTRoundTrip(t *testing.T) {
	s := &authService{jwtSecret: "secret"}
	token, err := s.generateToken("u1")
	if err != nil {
		t.Fatal(err)
	}
	if id, err := ValidateJWTToken(token, "secret"); err != nil || id != "u1" {
		t.Errorf("got %q, %v", id, err)
	}
	if _, err := ValidateJWTToken(token, "other"); err == nil {
		t.Error("token signed with another secret was accepted")
	}
}
