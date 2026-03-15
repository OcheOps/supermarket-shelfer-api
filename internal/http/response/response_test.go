package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

func TestErr_StructuredFormat(t *testing.T) {
	w := httptest.NewRecorder()
	w.Header().Set("X-Request-ID", "test-req-123")

	Err(w, http.StatusNotFound, types.CodeNotFound, "resource not found")

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}

	var resp errorEnvelope
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if resp.Error.Code != types.CodeNotFound {
		t.Errorf("code = %q, want %q", resp.Error.Code, types.CodeNotFound)
	}
	if resp.Error.Message != "resource not found" {
		t.Errorf("message = %q, want 'resource not found'", resp.Error.Message)
	}
	if resp.RequestID != "test-req-123" {
		t.Errorf("request_id = %q, want 'test-req-123'", resp.RequestID)
	}
}

func TestJSON_StructuredFormat(t *testing.T) {
	w := httptest.NewRecorder()
	w.Header().Set("X-Request-ID", "req-456")

	JSON(w, http.StatusOK, map[string]string{"key": "value"})

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}

	var resp successEnvelope
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if resp.RequestID != "req-456" {
		t.Errorf("request_id = %q, want 'req-456'", resp.RequestID)
	}

	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("data type = %T, want map[string]any", resp.Data)
	}
	if data["key"] != "value" {
		t.Errorf("data.key = %v, want 'value'", data["key"])
	}
}

func TestValidationErr_Format(t *testing.T) {
	w := httptest.NewRecorder()

	ValidationErr(w, types.ValidationErrors{
		{Field: "email", Message: "is required"},
	})

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", w.Code)
	}

	var raw map[string]json.RawMessage
	json.NewDecoder(w.Body).Decode(&raw)

	var errBody struct {
		Code   string                  `json:"code"`
		Errors types.ValidationErrors `json:"errors"`
	}
	json.Unmarshal(raw["error"], &errBody)

	if types.ErrorCode(errBody.Code) != types.CodeValidationFailed {
		t.Errorf("code = %q, want 'validation_failed'", errBody.Code)
	}
	if len(errBody.Errors) != 1 || errBody.Errors[0].Field != "email" {
		t.Errorf("unexpected errors: %+v", errBody.Errors)
	}
}
