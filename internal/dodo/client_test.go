package dodo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/farrasnazhif/go-starter/internal/entity"
	standardwebhooks "github.com/standard-webhooks/standard-webhooks/libraries/go"
)

func TestRequests(t *testing.T) {
	var method, path, auth string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, auth, body = r.Method, r.URL.Path, r.Header.Get("Authorization"), nil
		json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"session_id":"cks_1","checkout_url":"https://checkout.test/cks_1"}`))
	}))
	defer srv.Close()
	c := NewClient(Config{APIKey: "key", BaseURL: srv.URL, ProductID: "pdt_1"})

	got, err := c.CreateCheckout(context.Background(), &entity.User{ID: "u1", Email: "a@example.com", Username: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if got.SessionID != "cks_1" || got.URL != "https://checkout.test/cks_1" {
		t.Errorf("checkout: got %+v", got)
	}
	if method != "POST" || path != "/checkouts" || auth != "Bearer key" {
		t.Errorf("checkout request: %s %s %s", method, path, auth)
	}
	if meta, _ := body["metadata"].(map[string]any); meta["user_id"] != "u1" {
		t.Errorf("metadata: got %v", body["metadata"])
	}

	if err := c.CancelSubscription(context.Background(), "sub_1", "too expensive", false); err != nil {
		t.Fatal(err)
	}
	if method != "PATCH" || path != "/subscriptions/sub_1" || body["status"] != "cancelled" {
		t.Errorf("cancel request: %s %s %v", method, path, body)
	}

	if err := c.CancelSubscription(context.Background(), "sub_1", "too expensive", true); err != nil {
		t.Fatal(err)
	}
	if body["cancel_at_next_billing_date"] != true || body["status"] != nil {
		t.Errorf("scheduled cancel request: %v", body)
	}
}

func TestVerifyWebhook(t *testing.T) {
	const key = "whsec_c2VjcmV0LXNlY3JldC1zZWNyZXQ="
	payload, now := []byte(`{"type":"subscription.active"}`), time.Now()
	wh, err := standardwebhooks.NewWebhook(key)
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := wh.Sign("msg_1", now, payload)
	h := http.Header{}
	h.Set("webhook-id", "msg_1")
	h.Set("webhook-timestamp", strconv.FormatInt(now.Unix(), 10))
	h.Set("webhook-signature", sig)

	if err := NewClient(Config{WebhookKey: key}).VerifyWebhook(h, payload); err != nil {
		t.Errorf("valid signature rejected: %v", err)
	}
	if NewClient(Config{WebhookKey: key}).VerifyWebhook(h, []byte(`{"type":"tampered"}`)) == nil {
		t.Error("tampered body accepted")
	}
	if NewClient(Config{}).VerifyWebhook(h, payload) == nil {
		t.Error("webhook accepted without a configured key")
	}
}
