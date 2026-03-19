package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func urlParamUUID(r *http.Request, name string) (uuid.UUID, error) {
	return uuid.Parse(chi.URLParam(r, name))
}

func paginationFromRequest(r *http.Request) types.PaginationParams {
	p := types.DefaultPagination()

	if v := r.URL.Query().Get("page"); v != "" {
		if page, err := strconv.Atoi(v); err == nil && page > 0 {
			p.Page = page
		}
	}
	if v := r.URL.Query().Get("per_page"); v != "" {
		if pp, err := strconv.Atoi(v); err == nil && pp > 0 && pp <= 100 {
			p.PerPage = pp
		}
	}
	return p
}

func handleServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, types.ErrNotFound):
		response.Err(w, http.StatusNotFound, types.CodeNotFound, "resource not found")
	case errors.Is(err, types.ErrConflict):
		response.Err(w, http.StatusConflict, types.CodeConflict, "resource already exists")
	case errors.Is(err, types.ErrUnauthorized):
		response.Err(w, http.StatusUnauthorized, types.CodeUnauthorized, "unauthorized")
	case errors.Is(err, types.ErrForbidden):
		response.Err(w, http.StatusForbidden, types.CodeForbidden, "forbidden")
	case errors.Is(err, types.ErrSubscriptionLimit):
		response.Err(w, http.StatusPaymentRequired, types.CodeSubscriptionBranchLimit, "subscription limit reached")
	case errors.Is(err, types.ErrInvalidInput):
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, err.Error())
	case errors.Is(err, types.ErrPaymentRequestPending):
		response.Err(w, http.StatusConflict, types.CodePaymentRequestPending, "a payment request of this type is already pending")
	case errors.Is(err, types.ErrInvalidRequestType):
		response.Err(w, http.StatusBadRequest, types.CodeInvalidRequestType, "invalid request type")
	case errors.Is(err, types.ErrInvalidRequestedTier):
		response.Err(w, http.StatusBadRequest, types.CodeInvalidRequestedTier, "invalid requested tier")
	case errors.Is(err, types.ErrBillingActionBlocked):
		response.Err(w, http.StatusUnprocessableEntity, types.CodeBillingActionBlocked, "this billing action is not allowed")
	default:
		var ve types.ValidationErrors
		if errors.As(err, &ve) {
			response.ValidationErr(w, ve)
			return
		}
		// Log the actual error for debugging but return a friendly message
		slog.Error("unhandled service error", "error", err.Error())
		// If the error message is user-friendly (not a stack trace), show it
		msg := err.Error()
		if len(msg) > 100 || strings.Contains(msg, "pq:") || strings.Contains(msg, "sql:") {
			msg = "Something went wrong. Please try again."
		}
		response.Err(w, http.StatusInternalServerError, types.CodeInternalError, msg)
	}
}

// sanitizeFilename strips path components and dangerous characters from an upload filename.
func sanitizeFilename(name string) string {
	// Strip directory components
	name = filepath.Base(name)
	// Replace backslashes (Windows paths)
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	// Remove non-printable characters
	name = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) && r != '/' && r != '\\' && r != '\x00' {
			return r
		}
		return -1
	}, name)
	// Limit length
	if len(name) > 255 {
		name = name[:255]
	}
	if name == "." || name == ".." || name == "" {
		return ""
	}
	return name
}
