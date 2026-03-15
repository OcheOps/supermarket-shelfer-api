package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type BillingHandler struct {
	billing *service.BillingService
}

func NewBillingHandler(billing *service.BillingService) *BillingHandler {
	return &BillingHandler{billing: billing}
}

// --- Owner endpoints ---

func (h *BillingHandler) CreateRequest(w http.ResponseWriter, r *http.Request) {
	var req service.CreatePaymentRequestInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	pr, err := h.billing.CreateRequest(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, pr)
}

func (h *BillingHandler) ListTenantRequests(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	params := paginationFromRequest(r)

	requests, total, err := h.billing.ListRequestsForTenant(r.Context(), tenantID, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, requests, params.Page, params.PerPage, total)
}

func (h *BillingHandler) GetTenantRequest(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	requestID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request id")
		return
	}

	pr, err := h.billing.GetRequestForTenant(r.Context(), tenantID, requestID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, pr)
}

// --- Superadmin endpoints ---

func (h *BillingHandler) AdminListRequests(w http.ResponseWriter, r *http.Request) {
	params := paginationFromRequest(r)
	statusFilter := r.URL.Query().Get("status")

	requests, total, err := h.billing.ListAllRequests(r.Context(), statusFilter, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, requests, params.Page, params.PerPage, total)
}

func (h *BillingHandler) AdminGetRequest(w http.ResponseWriter, r *http.Request) {
	requestID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request id")
		return
	}

	pr, err := h.billing.GetRequest(r.Context(), requestID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, pr)
}

func (h *BillingHandler) AdminMarkPaid(w http.ResponseWriter, r *http.Request) {
	requestID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request id")
		return
	}

	var req service.MarkPaidInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.RequestID = requestID
	req.ReviewerID = middleware.UserIDFromContext(r.Context())

	pr, err := h.billing.MarkPaid(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, pr)
}

func (h *BillingHandler) AdminReject(w http.ResponseWriter, r *http.Request) {
	requestID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request id")
		return
	}

	var req service.RejectInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.RequestID = requestID
	req.ReviewerID = middleware.UserIDFromContext(r.Context())

	pr, err := h.billing.Reject(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, pr)
}

func (h *BillingHandler) AdminDeactivateSubscription(w http.ResponseWriter, r *http.Request) {
	tenantID, err := urlParamUUID(r, "tenant_id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid tenant id")
		return
	}

	actorID := middleware.UserIDFromContext(r.Context())

	if err := h.billing.DeactivateSubscription(r.Context(), tenantID, actorID); err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "deactivated"})
}
