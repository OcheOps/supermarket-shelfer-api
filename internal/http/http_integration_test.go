//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/supermarket-shelfer/shelfer-api/internal/auth"
	"github.com/supermarket-shelfer/shelfer-api/internal/config"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	apphttp "github.com/supermarket-shelfer/shelfer-api/internal/http"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/handlers"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	waprovider "github.com/supermarket-shelfer/shelfer-api/internal/integrations/whatsapp"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/sse"
	"github.com/supermarket-shelfer/shelfer-api/internal/testutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

var (
	testDB     *testutil.TestDB
	testRouter http.Handler
	jwtMgr     *auth.JWTManager
	testLog    *slog.Logger
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	testLog = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	var err error
	testDB, err = testutil.SetupTestDB(ctx)
	if err != nil {
		slog.Error("failed to setup test DB", "error", err)
		os.Exit(1)
	}

	jwtMgr = auth.NewJWTManager(config.JWTConfig{
		Secret:          "http-integration-test-secret-32c",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	})

	txm := db.NewTxManager(testDB.Pool)
	pool := testDB.Pool

	auditSvc := service.NewAuditService(repository.NewAuditRepository(pool), testLog)
	authSvc := service.NewAuthService(repository.NewUserRepository(pool), repository.NewRefreshTokenRepository(pool), jwtMgr, testLog)
	tenantSvc := service.NewTenantService(repository.NewTenantRepository(pool), repository.NewSubscriptionRepository(pool), repository.NewUserRepository(pool), auditSvc, txm, testLog)
	userSvc := service.NewUserService(repository.NewUserRepository(pool), repository.NewSubscriptionRepository(pool), auditSvc, testLog)
	branchSvc := service.NewBranchService(repository.NewBranchRepository(pool), repository.NewSubscriptionRepository(pool), auditSvc, testLog)
	deviceSvc := service.NewDeviceService(repository.NewDeviceRepository(pool), repository.NewBranchRepository(pool), auditSvc, testLog)
	productSvc := service.NewProductService(repository.NewProductRepository(pool), auditSvc, testLog)
	inventorySvc := service.NewInventoryService(repository.NewInventoryRepository(pool), txm, auditSvc, testLog)
	saleSvc := service.NewSaleService(repository.NewSaleRepository(pool), testLog)
	subscriptionSvc := service.NewSubscriptionService(repository.NewSubscriptionRepository(pool), auditSvc, testLog)
	syncSvc := service.NewSyncService(repository.NewSyncEventRepository(pool), repository.NewDeviceRepository(pool), repository.NewActivityRepository(pool), txm, nil, testLog)

	h := apphttp.Handlers{
		Auth:         handlers.NewAuthHandler(authSvc),
		Tenant:       handlers.NewTenantHandler(tenantSvc),
		User:         handlers.NewUserHandler(userSvc),
		Branch:       handlers.NewBranchHandler(branchSvc),
		Product:      handlers.NewProductHandler(productSvc),
		Device:       handlers.NewDeviceHandler(deviceSvc),
		Inventory:    handlers.NewInventoryHandler(inventorySvc),
		Sale:         handlers.NewSaleHandler(saleSvc),
		Sync:         handlers.NewSyncHandler(syncSvc),
		Subscription: handlers.NewSubscriptionHandler(subscriptionSvc),
		Health:       handlers.NewHealthHandler(pool),
		SSE:          handlers.NewSSEHandler(sse.NewBroker()),
		Billing:      handlers.NewBillingHandler(service.NewBillingService(repository.NewPaymentRequestRepository(pool), repository.NewSubscriptionRepository(pool), auditSvc, txm, testLog)),
		Admin:        handlers.NewAdminHandler(service.NewAdminService(repository.NewAdminRepository(pool), testLog)),
		Onboarding:   handlers.NewOnboardingHandler(service.NewOnboardingService(repository.NewOnboardingRepository(pool), auditSvc, testLog)),
		Import:       handlers.NewImportHandler(service.NewImportService(repository.NewImportJobRepository(pool), repository.NewProductRepository(pool), repository.NewInventoryRepository(pool), repository.NewBranchRepository(pool), auditSvc, txm, testLog)),
		WhatsApp:     handlers.NewWhatsAppHandler(service.NewWhatsAppService(repository.NewWhatsAppRepository(pool), waprovider.NewNoopProvider(), auditSvc, testLog), service.NewSaleService(repository.NewSaleRepository(pool), testLog)),
	}

	corsConfig := middleware.CORSConfig{
		AllowedOrigins: []string{"*"}, AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
	}
	testRouter = apphttp.NewRouter(h, jwtMgr, corsConfig, testLog)

	code := m.Run()
	testDB.Teardown(ctx)
	os.Exit(code)
}

func jsonBody(v any) *bytes.Buffer {
	b, _ := json.Marshal(v)
	return bytes.NewBuffer(b)
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	RequestID string `json:"request_id"`
}

func seedAuthUser(t *testing.T) (tenantID, userID string, accessToken string) {
	t.Helper()
	ctx := context.Background()
	testDB.TruncateAll(ctx)

	now := timeutil.Now()
	tid := id.New()
	uid := id.New()

	repository.NewTenantRepository(testDB.Pool).Create(ctx, &domain.Tenant{ID: tid, Name: "HTTP Test", CreatedAt: now, UpdatedAt: now})
	repository.NewSubscriptionRepository(testDB.Pool).Create(ctx, &domain.Subscription{
		ID: id.New(), TenantID: tid, Tier: domain.TierSingle, Status: domain.SubscriptionActive,
		MaxBranches: 1, MaxUsers: 5, FeaturesJSON: map[string]bool{}, CreatedAt: now, UpdatedAt: now,
	})

	hash, _ := auth.HashPassword("testpassword123")
	repository.NewUserRepository(testDB.Pool).Create(ctx, &domain.User{
		ID: uid, TenantID: tid, Name: "HTTP User", Email: "httptest@test.com",
		PasswordHash: hash, Role: domain.RoleOwner, IsActive: true, CreatedAt: now, UpdatedAt: now,
	})

	user := &domain.User{ID: uid, TenantID: tid, Role: domain.RoleOwner}
	pair, _ := jwtMgr.GenerateTokenPair(user)

	return tid.String(), uid.String(), pair.AccessToken
}

func seedCashierToken(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	now := timeutil.Now()

	tid := id.New()
	uid := id.New()
	repository.NewTenantRepository(testDB.Pool).Create(ctx, &domain.Tenant{ID: tid, Name: "Cashier Test", CreatedAt: now, UpdatedAt: now})
	repository.NewSubscriptionRepository(testDB.Pool).Create(ctx, &domain.Subscription{
		ID: id.New(), TenantID: tid, Tier: domain.TierSingle, Status: domain.SubscriptionActive,
		MaxBranches: 1, MaxUsers: 5, FeaturesJSON: map[string]bool{}, CreatedAt: now, UpdatedAt: now,
	})
	hash, _ := auth.HashPassword("cashierpass123")
	repository.NewUserRepository(testDB.Pool).Create(ctx, &domain.User{
		ID: uid, TenantID: tid, Name: "Cashier", Email: fmt.Sprintf("cashier-%s@test.com", uid),
		PasswordHash: hash, Role: domain.RoleCashier, IsActive: true, CreatedAt: now, UpdatedAt: now,
	})
	user := &domain.User{ID: uid, TenantID: tid, Role: domain.RoleCashier}
	pair, _ := jwtMgr.GenerateTokenPair(user)
	return pair.AccessToken
}

// --- Test 1: Login happy path ---

func TestHTTP_Login_HappyPath(t *testing.T) {
	ctx := context.Background()
	testDB.TruncateAll(ctx)

	now := timeutil.Now()
	tid := id.New()
	repository.NewTenantRepository(testDB.Pool).Create(ctx, &domain.Tenant{ID: tid, Name: "Login Test", CreatedAt: now, UpdatedAt: now})
	repository.NewSubscriptionRepository(testDB.Pool).Create(ctx, &domain.Subscription{
		ID: id.New(), TenantID: tid, Tier: domain.TierSingle, Status: domain.SubscriptionActive,
		MaxBranches: 1, MaxUsers: 5, FeaturesJSON: map[string]bool{}, CreatedAt: now, UpdatedAt: now,
	})
	hash, _ := auth.HashPassword("loginpassword")
	repository.NewUserRepository(testDB.Pool).Create(ctx, &domain.User{
		ID: id.New(), TenantID: tid, Name: "Login User", Email: "login@test.com",
		PasswordHash: hash, Role: domain.RoleOwner, IsActive: true, CreatedAt: now, UpdatedAt: now,
	})

	body := jsonBody(map[string]string{"email": "login@test.com", "password": "loginpassword"})
	req := httptest.NewRequest("POST", "/api/v1/auth/login", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	testRouter.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200. Body: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Data struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	json.NewDecoder(w.Body).Decode(&resp)

	if resp.Data.AccessToken == "" {
		t.Error("access_token should not be empty")
	}
	if resp.Data.RefreshToken == "" {
		t.Error("refresh_token should not be empty")
	}
}

// --- Test 2: Authenticated endpoint access ---

func TestHTTP_AuthenticatedEndpoint(t *testing.T) {
	_, _, token := seedAuthUser(t)

	req := httptest.NewRequest("GET", "/api/v1/products", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	testRouter.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("products status = %d, want 200. Body: %s", w.Code, w.Body.String())
	}
}

// --- Test 3: Role-based denial ---

func TestHTTP_RoleBasedDenial(t *testing.T) {
	ctx := context.Background()
	testDB.TruncateAll(ctx)

	cashierToken := seedCashierToken(t)

	// Cashier tries to create a branch (owner-only)
	body := jsonBody(map[string]string{"name": "Forbidden Branch", "code": "FB01"})
	req := httptest.NewRequest("POST", "/api/v1/branches", body)
	req.Header.Set("Authorization", "Bearer "+cashierToken)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	testRouter.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}

	var errResp errorResponse
	json.NewDecoder(w.Body).Decode(&errResp)
	if types.ErrorCode(errResp.Error.Code) != types.CodeForbidden {
		t.Errorf("error code = %q, want %q", errResp.Error.Code, types.CodeForbidden)
	}
}

// --- Test 4: Validation failure ---

func TestHTTP_ValidationFailure(t *testing.T) {
	_, _, token := seedAuthUser(t)

	// Missing required fields
	body := jsonBody(map[string]string{"name": ""})
	req := httptest.NewRequest("POST", "/api/v1/products", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	testRouter.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}

	var errResp errorResponse
	json.NewDecoder(w.Body).Decode(&errResp)
	if types.ErrorCode(errResp.Error.Code) != types.CodeBadRequest {
		t.Errorf("error code = %q, want %q", errResp.Error.Code, types.CodeBadRequest)
	}
}

// --- Test 5: Request ID propagation ---

func TestHTTP_RequestIDPropagation(t *testing.T) {
	customID := "test-req-id-12345"
	req := httptest.NewRequest("GET", "/health", nil)
	req.Header.Set("X-Request-ID", customID)
	w := httptest.NewRecorder()

	testRouter.ServeHTTP(w, req)

	gotID := w.Header().Get("X-Request-ID")
	if gotID != customID {
		t.Errorf("response X-Request-ID = %q, want %q", gotID, customID)
	}

	// Also verify it appears in the JSON body
	var resp struct {
		RequestID string `json:"request_id"`
	}
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.RequestID != customID {
		t.Errorf("body request_id = %q, want %q", resp.RequestID, customID)
	}
}

// --- Test 6: Sync duplicate event via HTTP ---

func TestHTTP_SyncDuplicateEvent(t *testing.T) {
	ctx := context.Background()
	testDB.TruncateAll(ctx)

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 100)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	user := &domain.User{ID: seed.OwnerID, TenantID: seed.TenantID, Role: domain.RoleOwner}
	pair, _ := jwtMgr.GenerateTokenPair(user)

	salePayload, _ := json.Marshal(map[string]any{
		"external_sale_ref": "HTTP-SALE-1",
		"cashier_id":        seed.OwnerID,
		"total_amount":      2500,
		"payment_method":    "cash",
		"sold_at":           "2025-01-15T10:00:00Z",
		"items": []map[string]any{
			{"product_id": seed.ProductID, "quantity": 2, "unit_price": 2500, "line_total": 5000},
		},
	})

	syncBody := map[string]any{
		"device_id": seed.DeviceID,
		"events": []map[string]any{
			{
				"event_id":       "http-evt-dup-001",
				"event_type":     "sale.created",
				"aggregate_type": "sale",
				"aggregate_id":   "HTTP-SALE-1",
				"payload":        json.RawMessage(salePayload),
			},
		},
	}

	doRequest := func() *httptest.ResponseRecorder {
		body := jsonBody(syncBody)
		req := httptest.NewRequest("POST", "/api/v1/sync/events", body)
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		testRouter.ServeHTTP(w, req)
		return w
	}

	// First request
	w1 := doRequest()
	if w1.Code != http.StatusOK {
		t.Fatalf("first sync: status = %d, body: %s", w1.Code, w1.Body.String())
	}

	var resp1 struct {
		Data struct {
			Results []struct {
				EventID string `json:"event_id"`
				Status  string `json:"status"`
			} `json:"results"`
		} `json:"data"`
	}
	json.NewDecoder(w1.Body).Decode(&resp1)
	if resp1.Data.Results[0].Status != "processed" {
		t.Fatalf("first sync: expected 'processed', got %q", resp1.Data.Results[0].Status)
	}

	// Second request (duplicate)
	w2 := doRequest()
	if w2.Code != http.StatusOK {
		t.Fatalf("second sync: status = %d", w2.Code)
	}

	var resp2 struct {
		Data struct {
			Results []struct {
				EventID string `json:"event_id"`
				Status  string `json:"status"`
			} `json:"results"`
		} `json:"data"`
	}
	json.NewDecoder(w2.Body).Decode(&resp2)
	if resp2.Data.Results[0].Status != "skipped" {
		t.Errorf("second sync: expected 'skipped', got %q", resp2.Data.Results[0].Status)
	}
}
