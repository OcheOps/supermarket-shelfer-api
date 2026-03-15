//go:build integration

package service_test

import (
	"context"
	"testing"
	"time"

	authpkg "github.com/supermarket-shelfer/shelfer-api/internal/auth"
	"github.com/supermarket-shelfer/shelfer-api/internal/config"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
)

func TestRefreshTokenRotation(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	// Seed tenant + user with real bcrypt hash
	now := timeutil.Now()
	tenantID := id.New()
	userID := id.New()

	tenantRepo := repository.NewTenantRepository(testDB.Pool)
	subRepo := repository.NewSubscriptionRepository(testDB.Pool)
	userRepo := repository.NewUserRepository(testDB.Pool)

	tenantRepo.Create(ctx, &domain.Tenant{ID: tenantID, Name: "Auth Test Tenant", CreatedAt: now, UpdatedAt: now})

	subRepo.Create(ctx, &domain.Subscription{
		ID: id.New(), TenantID: tenantID, Tier: domain.TierSingle, Status: domain.SubscriptionActive,
		MaxBranches: 1, MaxUsers: 5, FeaturesJSON: map[string]bool{}, CreatedAt: now, UpdatedAt: now,
	})

	hash, _ := authpkg.HashPassword("testpassword123")
	userRepo.Create(ctx, &domain.User{
		ID: userID, TenantID: tenantID, Name: "Auth User", Email: "authtest@test.com",
		PasswordHash: hash, Role: domain.RoleOwner, IsActive: true, CreatedAt: now, UpdatedAt: now,
	})

	jwtMgr := authpkg.NewJWTManager(config.JWTConfig{
		Secret:          "integration-test-secret-key-32ch",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	})
	refreshTokenRepo := repository.NewRefreshTokenRepository(testDB.Pool)
	authSvc := service.NewAuthService(userRepo, refreshTokenRepo, jwtMgr, testLog)

	// Step 1: Login
	loginResp, err := authSvc.Login(ctx, service.LoginRequest{
		Email:    "authtest@test.com",
		Password: "testpassword123",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if loginResp.AccessToken == "" || loginResp.RefreshToken == "" {
		t.Fatal("login should return both tokens")
	}

	originalRefresh := loginResp.RefreshToken

	// JWT NumericDate has second precision - ensure different IssuedAt
	time.Sleep(1100 * time.Millisecond)

	// Step 2: Refresh
	refreshResp, err := authSvc.Refresh(ctx, service.RefreshRequest{
		RefreshToken: originalRefresh,
	})
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if refreshResp.AccessToken == "" || refreshResp.RefreshToken == "" {
		t.Fatal("refresh should return both tokens")
	}
	if refreshResp.RefreshToken == originalRefresh {
		t.Error("new refresh token should differ from original")
	}

	newRefresh := refreshResp.RefreshToken

	// Step 3: Old token should be revoked
	oldHash := authpkg.HashToken(originalRefresh)
	oldToken, err := refreshTokenRepo.GetByHash(ctx, oldHash)
	if err != nil {
		t.Fatalf("get old token: %v", err)
	}
	if oldToken.RevokedAt == nil {
		t.Error("old refresh token should be revoked after rotation")
	}

	// Step 4: Using old token again should fail
	_, err = authSvc.Refresh(ctx, service.RefreshRequest{
		RefreshToken: originalRefresh,
	})
	if err == nil {
		t.Error("using revoked refresh token should fail")
	}

	// Step 5: New token should be valid
	newHash := authpkg.HashToken(newRefresh)
	newToken, err := refreshTokenRepo.GetByHash(ctx, newHash)
	if err != nil {
		t.Fatalf("get new token: %v", err)
	}
	if newToken.RevokedAt != nil {
		t.Error("new refresh token should not be revoked")
	}
}
