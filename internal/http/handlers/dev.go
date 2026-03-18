package handlers

import (
	"context"
	"net/http"

	waprovider "github.com/supermarket-shelfer/shelfer-api/internal/integrations/whatsapp"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type DevHandler struct {
	provider waprovider.Provider
}

func NewDevHandler(provider waprovider.Provider) *DevHandler {
	return &DevHandler{provider: provider}
}

func (h *DevHandler) TestWhatsApp(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Phone == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "phone is required")
		return
	}

	msg := "🚀 Shelfer Test Message\nIf you see this, WhatsApp is working."
	msgID, err := h.provider.SendText(context.Background(), req.Phone, msg)

	if err != nil {
		response.JSON(w, http.StatusOK, map[string]string{
			"status":  "failed",
			"error":   err.Error(),
			"message": "WhatsApp send failed",
		})
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"status":     "sent",
		"message_id": msgID,
		"message":    "Test message sent successfully",
	})
}
