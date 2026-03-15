package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type HealthHandler struct {
	db db.DBTX
}

func NewHealthHandler(d db.DBTX) *HealthHandler {
	return &HealthHandler{db: d}
}

func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	var ok int
	err := h.db.QueryRow(ctx, "SELECT 1").Scan(&ok)
	if err != nil {
		response.Err(w, http.StatusServiceUnavailable, types.CodeServiceUnavailable, "database unreachable")
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "ok", "db": "connected"})
}
