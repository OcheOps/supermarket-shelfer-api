package types

import (
	"errors"
	"testing"
)

func TestValidationErrors_Error(t *testing.T) {
	ve := ValidationErrors{
		{Field: "email", Message: "is required"},
		{Field: "name", Message: "is too short"},
	}

	msg := ve.Error()
	if msg != "validation failed: email is required" {
		t.Errorf("unexpected error message: %s", msg)
	}
}

func TestValidationErrors_Empty(t *testing.T) {
	ve := ValidationErrors{}
	if ve.Error() != "validation failed" {
		t.Errorf("unexpected error message: %s", ve.Error())
	}
}

func TestValidationErrors_As(t *testing.T) {
	ve := ValidationErrors{{Field: "x", Message: "bad"}}
	var target ValidationErrors
	if !errors.As(ve, &target) {
		t.Error("should match with errors.As")
	}
}

func TestSentinelErrors(t *testing.T) {
	if !errors.Is(ErrNotFound, ErrNotFound) {
		t.Error("ErrNotFound should match itself")
	}
	if errors.Is(ErrNotFound, ErrConflict) {
		t.Error("ErrNotFound should not match ErrConflict")
	}
}
