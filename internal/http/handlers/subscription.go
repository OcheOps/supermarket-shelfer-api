package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type SubscriptionHandler struct {
	subscriptionService *service.SubscriptionService
}

func NewSubscriptionHandler(subscriptionService *service.SubscriptionService) *SubscriptionHandler {
	return &SubscriptionHandler{subscriptionService: subscriptionService}
}

func (h *SubscriptionHandler) Get(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	sub, err := h.subscriptionService.Get(r.Context(), tenantID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, sub)
}

func (h *SubscriptionHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req service.UpdateSubscriptionRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	sub, err := h.subscriptionService.Update(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, sub)
}
