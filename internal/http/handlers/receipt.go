package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type ReceiptHandler struct {
	receipts *service.ReceiptService
}

func NewReceiptHandler(receipts *service.ReceiptService) *ReceiptHandler {
	return &ReceiptHandler{receipts: receipts}
}

func (h *ReceiptHandler) Send(w http.ResponseWriter, r *http.Request) {
	var req service.SendReceiptInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	result, err := h.receipts.Send(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}
