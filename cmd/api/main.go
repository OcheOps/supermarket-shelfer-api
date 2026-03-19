package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/supermarket-shelfer/shelfer-api/internal/auth"
	"github.com/supermarket-shelfer/shelfer-api/internal/config"
	apphttp "github.com/supermarket-shelfer/shelfer-api/internal/http"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/handlers"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	waprovider "github.com/supermarket-shelfer/shelfer-api/internal/integrations/whatsapp"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/logger"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/sse"
	"github.com/supermarket-shelfer/shelfer-api/migrations"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log := logger.New(cfg.App.LogLevel)
	slog.SetDefault(log)
	log.Info("starting shelfer-api", "env", cfg.App.Env, "port", cfg.App.Port)

	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DB, log)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	if cfg.App.RunMigrationsOnStart {
		log.Info("running embedded migrations")
		if err := db.RunEmbeddedMigrations(ctx, pool, migrations.FS, log); err != nil {
			return fmt.Errorf("run migrations: %w", err)
		}
	}

	txm := db.NewTxManager(pool)
	jwtManager := auth.NewJWTManager(cfg.JWT)

	// Repositories
	tenantRepo := repository.NewTenantRepository(pool)
	subscriptionRepo := repository.NewSubscriptionRepository(pool)
	userRepo := repository.NewUserRepository(pool)
	branchRepo := repository.NewBranchRepository(pool)
	deviceRepo := repository.NewDeviceRepository(pool)
	productRepo := repository.NewProductRepository(pool)
	inventoryRepo := repository.NewInventoryRepository(pool)
	saleRepo := repository.NewSaleRepository(pool)
	syncEventRepo := repository.NewSyncEventRepository(pool)
	auditRepo := repository.NewAuditRepository(pool)
	refreshTokenRepo := repository.NewRefreshTokenRepository(pool)
	paymentRequestRepo := repository.NewPaymentRequestRepository(pool)
	adminRepo := repository.NewAdminRepository(pool)
	onboardingRepo := repository.NewOnboardingRepository(pool)
	importRepo := repository.NewImportJobRepository(pool)
	whatsappRepo := repository.NewWhatsAppRepository(pool)
	insightsRepo := repository.NewInsightsRepository(pool)

	activityRepo := repository.NewActivityRepository(pool)

	// Services
	auditSvc := service.NewAuditService(auditRepo, log)
	authSvc := service.NewAuthService(userRepo, refreshTokenRepo, activityRepo, jwtManager, log)
	tenantSvc := service.NewTenantService(tenantRepo, subscriptionRepo, userRepo, auditSvc, txm, log)
	userSvc := service.NewUserService(userRepo, subscriptionRepo, auditSvc, log)
	branchSvc := service.NewBranchService(branchRepo, subscriptionRepo, auditSvc, log)
	deviceSvc := service.NewDeviceService(deviceRepo, branchRepo, auditSvc, log)
	productSvc := service.NewProductService(productRepo, auditSvc, log)
	inventorySvc := service.NewInventoryService(inventoryRepo, txm, auditSvc, log)
	saleSvc := service.NewSaleService(saleRepo, log)
	subscriptionSvc := service.NewSubscriptionService(subscriptionRepo, auditSvc, log)
	sseBroker := sse.NewBroker()
	syncSvc := service.NewSyncService(syncEventRepo, deviceRepo, activityRepo, txm, sseBroker, log)
	billingSvc := service.NewBillingService(paymentRequestRepo, subscriptionRepo, auditSvc, txm, log)
	adminSvc := service.NewAdminService(adminRepo, log)
	onboardingSvc := service.NewOnboardingService(onboardingRepo, auditSvc, log)
	importSvc := service.NewImportService(importRepo, productRepo, inventoryRepo, branchRepo, auditSvc, txm, log)
	// Select WhatsApp provider based on config
	var waProvider waprovider.Provider
	switch cfg.WhatsApp.Provider {
	case "gowa":
		waProvider = waprovider.NewGowaProvider(cfg.WhatsApp.GowaBaseURL, cfg.WhatsApp.GowaDeviceID)
		log.Info("whatsapp provider: gowa", "base_url", cfg.WhatsApp.GowaBaseURL)
	case "whapi":
		waProvider = waprovider.NewWhapiProvider(cfg.WhatsApp.WhapiToken)
		log.Info("whatsapp provider: whapi")
	default:
		waProvider = waprovider.NewNoopProvider()
		log.Info("whatsapp provider: noop")
	}
	whatsappSvc := service.NewWhatsAppService(whatsappRepo, waProvider, auditSvc, log)
	insightsSvc := service.NewInsightsService(insightsRepo, log)
	receiptSvc := service.NewReceiptService(saleRepo, whatsappRepo, waProvider, log)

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
		SSE:          handlers.NewSSEHandler(sseBroker),
		Billing:      handlers.NewBillingHandler(billingSvc),
		Admin:        handlers.NewAdminHandler(adminSvc),
		Onboarding:   handlers.NewOnboardingHandler(onboardingSvc),
		Import:       handlers.NewImportHandler(importSvc),
		WhatsApp:     handlers.NewWhatsAppHandler(whatsappSvc, saleSvc),
		Insights:     handlers.NewInsightsHandler(insightsSvc),
		Receipt:      handlers.NewReceiptHandler(receiptSvc),
		Dev:          handlers.NewDevHandler(waProvider),
		Activity:     handlers.NewActivityHandler(activityRepo),
		Impersonate:  handlers.NewImpersonateHandler(userRepo, jwtManager),
	}

	corsConfig := middleware.CORSConfig{
		AllowedOrigins:   cfg.CORS.AllowedOrigins,
		AllowedMethods:   cfg.CORS.AllowedMethods,
		AllowedHeaders:   cfg.CORS.AllowedHeaders,
		AllowCredentials: cfg.CORS.AllowCredentials,
		MaxAge:           86400,
	}

	router := apphttp.NewRouter(h, jwtManager, corsConfig, log)

	srv := &http.Server{
		Addr:         ":" + cfg.App.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("server listening", "addr", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		log.Info("shutdown signal received", "signal", sig)
	case err := <-errCh:
		if err != http.ErrServerClosed {
			return fmt.Errorf("server error: %w", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server shutdown: %w", err)
	}

	log.Info("server stopped gracefully")
	return nil
}
