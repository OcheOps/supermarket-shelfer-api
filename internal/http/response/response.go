package response

import (
	"encoding/json"
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type errorBody struct {
	Code    types.ErrorCode `json:"code"`
	Message string          `json:"message"`
}

type errorEnvelope struct {
	Error     errorBody `json:"error"`
	RequestID string    `json:"request_id,omitempty"`
}

type successEnvelope struct {
	Data      any    `json:"data,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

type paginatedEnvelope struct {
	Data       any    `json:"data"`
	Pagination paging `json:"pagination"`
	RequestID  string `json:"request_id,omitempty"`
}

type paging struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	TotalCount int `json:"total_count"`
	TotalPages int `json:"total_pages"`
}

func JSON(w http.ResponseWriter, status int, data any) {
	reqID := w.Header().Get("X-Request-ID")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(successEnvelope{Data: data, RequestID: reqID})
}

// Paginated writes a list response with top-level pagination metadata.
// Output shape: {"data": [...], "pagination": {...}, "request_id": "..."}
func Paginated(w http.ResponseWriter, status int, data any, page, perPage, totalCount int) {
	reqID := w.Header().Get("X-Request-ID")
	totalPages := totalCount / perPage
	if totalCount%perPage > 0 {
		totalPages++
	}

	// Ensure nil slices serialize as [] not null
	if data == nil {
		data = []struct{}{}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(paginatedEnvelope{
		Data: data,
		Pagination: paging{
			Page:       page,
			PerPage:    perPage,
			TotalCount: totalCount,
			TotalPages: totalPages,
		},
		RequestID: reqID,
	})
}

func Err(w http.ResponseWriter, status int, code types.ErrorCode, msg string) {
	reqID := w.Header().Get("X-Request-ID")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(errorEnvelope{
		Error:     errorBody{Code: code, Message: msg},
		RequestID: reqID,
	})
}

func ValidationErr(w http.ResponseWriter, errs types.ValidationErrors) {
	reqID := w.Header().Get("X-Request-ID")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	json.NewEncoder(w).Encode(struct {
		Error struct {
			Code   types.ErrorCode        `json:"code"`
			Errors types.ValidationErrors `json:"errors"`
		} `json:"error"`
		RequestID string `json:"request_id,omitempty"`
	}{
		Error: struct {
			Code   types.ErrorCode        `json:"code"`
			Errors types.ValidationErrors `json:"errors"`
		}{Code: types.CodeValidationFailed, Errors: errs},
		RequestID: reqID,
	})
}

func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}
