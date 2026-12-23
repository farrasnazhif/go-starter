package response

type Subscription struct {
	SessionID   string `json:"session_id"`
	CheckoutURL string `json:"checkout_url"`
}
