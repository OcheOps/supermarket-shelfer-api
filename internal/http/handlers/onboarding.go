package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type OnboardingHandler struct {
	onboarding *service.OnboardingService
}

func NewOnboardingHandler(onboarding *service.OnboardingService) *OnboardingHandler {
	return &OnboardingHandler{onboarding: onboarding}
}

func (h *OnboardingHandler) GetSummary(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	summary, err := h.onboarding.GetSummary(r.Context(), tenantID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, summary)
}

func (h *OnboardingHandler) UpdateBusinessProfile(w http.ResponseWriter, r *http.Request) {
	var req service.UpdateBusinessProfileInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	bp, err := h.onboarding.UpdateBusinessProfile(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, bp)
}

func (h *OnboardingHandler) Recalculate(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	summary, err := h.onboarding.Recalculate(r.Context(), tenantID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, summary)
}

// --- Admin ---

func (h *OnboardingHandler) AdminSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.onboarding.GetAdminSummary(r.Context())
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, summary)
}

func (h *OnboardingHandler) AdminTenantOnboarding(w http.ResponseWriter, r *http.Request) {
	tenantID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid tenant id")
		return
	}

	summary, err := h.onboarding.GetAdminTenantOnboarding(r.Context(), tenantID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, summary)
}
