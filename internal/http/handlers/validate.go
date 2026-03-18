package handlers

import (
	"net/http"
	"strings"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

const (
	maxNameLen     = 200
	maxEmailLen    = 254
	maxTextLen     = 500
	maxNotesLen    = 2000
	maxPasswordLen = 128
	minPasswordLen = 8
)

// validateStringLength checks a field doesn't exceed max length. Returns true if valid.
func validateStringLength(w http.ResponseWriter, field, value string, maxLen int) bool {
	if len(value) > maxLen {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, field+" exceeds maximum length")
		return false
	}
	return true
}

// validateRequired checks a field is not empty after trimming.
func validateRequired(w http.ResponseWriter, field, value string) bool {
	if strings.TrimSpace(value) == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, field+" is required")
		return false
	}
	return true
}

// validatePassword checks password meets length requirements.
func validatePassword(w http.ResponseWriter, password string) bool {
	if len(password) < minPasswordLen {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "password must be at least 8 characters")
		return false
	}
	if len(password) > maxPasswordLen {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "password exceeds maximum length")
		return false
	}
	return true
}
