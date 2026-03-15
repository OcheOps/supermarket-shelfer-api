package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/config"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
)

func newTestJWTManager() *JWTManager {
	return NewJWTManager(config.JWTConfig{
		Secret:          "test-secret-key-at-least-32-chars",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	})
}

func TestJWTManager_GenerateAndValidate(t *testing.T) {
	m := newTestJWTManager()
	user := &domain.User{
		ID:       uuid.New(),
		TenantID: uuid.New(),
		Role:     domain.RoleOwner,
	}

	pair, err := m.GenerateTokenPair(user)
	if err != nil {
		t.Fatalf("GenerateTokenPair: %v", err)
	}

	if pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatal("tokens should not be empty")
	}

	if pair.AccessToken == pair.RefreshToken {
		t.Fatal("access and refresh tokens should differ")
	}

	claims, err := m.ValidateToken(pair.AccessToken)
	if err != nil {
		t.Fatalf("ValidateToken: %v", err)
	}

	if claims.Subject != user.ID.String() {
		t.Errorf("subject = %s, want %s", claims.Subject, user.ID.String())
	}
	if claims.TenantID != user.TenantID {
		t.Errorf("tenant_id = %s, want %s", claims.TenantID, user.TenantID)
	}
	if claims.Role != domain.RoleOwner {
		t.Errorf("role = %s, want %s", claims.Role, domain.RoleOwner)
	}
}

func TestJWTManager_InvalidToken(t *testing.T) {
	m := newTestJWTManager()

	_, err := m.ValidateToken("invalid.token.string")
	if err == nil {
		t.Error("should return error for invalid token")
	}
}

func TestJWTManager_WrongSecret(t *testing.T) {
	m1 := newTestJWTManager()
	m2 := NewJWTManager(config.JWTConfig{
		Secret:          "different-secret-key-at-least-32",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	})

	user := &domain.User{ID: uuid.New(), TenantID: uuid.New(), Role: domain.RoleCashier}
	pair, _ := m1.GenerateTokenPair(user)

	_, err := m2.ValidateToken(pair.AccessToken)
	if err == nil {
		t.Error("should fail validation with wrong secret")
	}
}

func TestJWTManager_RefreshTokenTTL(t *testing.T) {
	m := newTestJWTManager()
	if m.RefreshTokenTTL() != 24*time.Hour {
		t.Errorf("RefreshTokenTTL = %v, want 24h", m.RefreshTokenTTL())
	}
}
