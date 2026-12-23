package dodo

import (
	"context"
	"net/http"
	"time"

	"github.com/dodopayments/dodopayments-go"
	"github.com/dodopayments/dodopayments-go/option"
	"github.com/dodopayments/dodopayments-go/shared"
	"github.com/farrasnazhif/go-starter/internal/entity"
	standardwebhooks "github.com/standard-webhooks/standard-webhooks/libraries/go"
)

type Config struct {
	APIKey     string
	WebhookKey string
	BaseURL    string
	ProductID  string
	ReturnURL  string
	CancelURL  string
}

type Client interface {
	CreateCheckout(ctx context.Context, user *entity.User) (*Checkout, error)
	CancelSubscription(ctx context.Context, subscriptionID, reason string, atPeriodEnd bool) error
	VerifyWebhook(headers http.Header, body []byte) error
}

type Checkout struct {
	SessionID string
	URL       string
}

type client struct {
	cfg Config
	api *dodopayments.Client
}

func NewClient(cfg Config) Client {
	return &client{
		cfg: cfg,
		api: dodopayments.NewClient(
			option.WithBearerToken(cfg.APIKey),
			option.WithBaseURL(cfg.BaseURL),
			option.WithRequestTimeout(8*time.Second), // per attempt; the SDK retries twice
		),
	}
}

func (c *client) CreateCheckout(ctx context.Context, user *entity.User) (*Checkout, error) {
	session, err := c.api.CheckoutSessions.New(ctx, dodopayments.CheckoutSessionNewParams{
		CheckoutSessionRequest: dodopayments.CheckoutSessionRequestParam{
			ProductCart: dodopayments.F([]dodopayments.ProductItemReqParam{{
				ProductID: dodopayments.F(c.cfg.ProductID),
				Quantity:  dodopayments.F(int64(1)),
			}}),
			Customer: dodopayments.F[dodopayments.CustomerRequestUnionParam](dodopayments.NewCustomerParam{
				Email: dodopayments.F(user.Email),
				Name:  dodopayments.F(user.Username),
			}),
			// Copied onto the subscription; webhooks use it to find the user.
			Metadata:  dodopayments.F(dodopayments.MetadataParam{"user_id": shared.UnionString(user.ID)}),
			ReturnURL: dodopayments.F(c.cfg.ReturnURL),
			CancelURL: dodopayments.F(c.cfg.CancelURL),
		},
	})
	if err != nil {
		return nil, err
	}
	return &Checkout{SessionID: session.SessionID, URL: session.CheckoutURL}, nil
}

func (c *client) CancelSubscription(ctx context.Context, subscriptionID, reason string, atPeriodEnd bool) error {
	params := dodopayments.SubscriptionUpdateParams{CancellationComment: dodopayments.F(reason)}
	if atPeriodEnd {
		params.CancelAtNextBillingDate = dodopayments.F(true)
	} else {
		params.Status = dodopayments.F(dodopayments.SubscriptionStatusCancelled)
	}
	_, err := c.api.Subscriptions.Update(ctx, subscriptionID, params)
	return err
}

func (c *client) VerifyWebhook(headers http.Header, body []byte) error {
	wh, err := standardwebhooks.NewWebhook(c.cfg.WebhookKey) // rejects an empty key
	if err != nil {
		return err
	}
	return wh.Verify(body, headers)
}
