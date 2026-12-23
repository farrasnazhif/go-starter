package handler

import (
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/farrasnazhif/go-starter/internal/dto/request"
	_ "github.com/farrasnazhif/go-starter/internal/dto/response"
	"github.com/farrasnazhif/go-starter/internal/entity"
	"github.com/farrasnazhif/go-starter/internal/helpers"
	"github.com/farrasnazhif/go-starter/internal/service"
)

type BillingHandler struct {
	billingService service.BillingService
}

func NewBillingHandler(billingService service.BillingService) *BillingHandler {
	return &BillingHandler{billingService: billingService}
}

// CreateSubscription godoc
//
//	@Summary		Create subscription
//	@Description	Create a Dodo Payments checkout session for the Pro plan
//	@Tags			billing
//	@Produce		json
//	@Security		BearerAuth
//	@Success		201	{object}	response.Subscription
//	@Failure		401
//	@Failure		409
//	@Failure		500
//	@Router			/billing/subscriptions [post]
func (h *BillingHandler) CreateSubscription(w http.ResponseWriter, r *http.Request) {
	userID := helpers.UserIDFromContext(r)

	result, err := h.billingService.CreateSubscription(r.Context(), userID)
	if errors.Is(err, entity.ErrAlreadySubscribed) {
		helpers.ErrorResponse(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		log.Printf("create subscription: %v", err)
		helpers.ErrorResponse(w, http.StatusInternalServerError, "failed to create subscription")
		return
	}

	helpers.SuccessResponse(w, http.StatusCreated, "Subscription created", result)
}

// CancelSubscription godoc
//
//	@Summary		Cancel subscription
//	@Description	Stop renewal of the Pro subscription; access continues until the end of the paid period
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body	request.CancelSubscription	false	"Cancellation reason"
//	@Success		200
//	@Failure		401
//	@Failure		500
//	@Router			/billing/subscriptions [delete]
func (h *BillingHandler) CancelSubscription(w http.ResponseWriter, r *http.Request) {
	userID := helpers.UserIDFromContext(r)

	var req request.CancelSubscription
	if err := helpers.ReadJSON(r, &req); err != nil {
		req.Reason = "User requested cancellation"
	}

	if err := h.billingService.CancelSubscription(r.Context(), userID, req.Reason); err != nil {
		log.Printf("cancel subscription: %v", err)
		helpers.ErrorResponse(w, http.StatusInternalServerError, "failed to cancel subscription")
		return
	}

	helpers.SuccessResponse(w, http.StatusOK, "Subscription cancelled", nil)
}

// Webhook godoc
//
//	@Summary		Dodo Payments webhook
//	@Description	Handle Dodo Payments subscription webhook events
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Success		200
//	@Failure		400
//	@Router			/billing/webhook [post]
func (h *BillingHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		helpers.ErrorResponse(w, http.StatusBadRequest, "invalid body")
		return
	}

	if err := h.billingService.HandleWebhook(r.Context(), r.Header, body); err != nil {
		log.Printf("dodo webhook: %v", err)
		helpers.ErrorResponse(w, http.StatusBadRequest, "webhook processing failed")
		return
	}

	helpers.SuccessResponse(w, http.StatusOK, "Webhook processed", nil)
}
