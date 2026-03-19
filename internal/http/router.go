package http

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/auth"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/handlers"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
)

type Handlers struct {
	Auth         *handlers.AuthHandler
	Tenant       *handlers.TenantHandler
	User         *handlers.UserHandler
	Branch       *handlers.BranchHandler
	Product      *handlers.ProductHandler
	Device       *handlers.DeviceHandler
	Inventory    *handlers.InventoryHandler
	Sale         *handlers.SaleHandler
	Sync         *handlers.SyncHandler
	Subscription *handlers.SubscriptionHandler
	Health       *handlers.HealthHandler
	SSE          *handlers.SSEHandler
	Billing      *handlers.BillingHandler
	Admin        *handlers.AdminHandler
	Onboarding   *handlers.OnboardingHandler
	Import       *handlers.ImportHandler
	WhatsApp     *handlers.WhatsAppHandler
	Insights     *handlers.InsightsHandler
	Receipt      *handlers.ReceiptHandler
	Dev          *handlers.DevHandler
	Activity     *handlers.ActivityHandler
	Impersonate  *handlers.ImpersonateHandler
}

func NewRouter(h Handlers, jwtManager *auth.JWTManager, corsConfig middleware.CORSConfig, log *slog.Logger) http.Handler {
	r := chi.NewRouter()

	publicLimiter := middleware.NewRateLimiter(20, time.Minute)
	uploadLimiter := middleware.NewRateLimiter(10, time.Minute)
	sendLimiter := middleware.NewRateLimiter(5, time.Minute)

	r.Use(middleware.RequestID)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.CORS(corsConfig))
	r.Use(middleware.Logging(log))
	r.Use(middleware.Recover(log))

	r.Get("/health", h.Health.Check)

	r.Route("/api/v1", func(r chi.Router) {
		// Dev endpoints (no auth for testing)
		r.Post("/dev/test-whatsapp", h.Dev.TestWhatsApp)

		r.Route("/auth", func(r chi.Router) {
			r.Use(publicLimiter.Middleware())
			r.Post("/login", h.Auth.Login)
			r.Post("/refresh", h.Auth.Refresh)
		})

		r.With(publicLimiter.Middleware()).Post("/tenants", h.Tenant.Create)

		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(jwtManager))

			r.Get("/tenants/{id}", h.Tenant.GetByID)

			r.Route("/users", func(r chi.Router) {
				r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner, domain.RoleBranchManager))
				r.Post("/", h.User.Create)
				r.Get("/", h.User.List)
				r.Get("/{id}", h.User.GetByID)
				r.Put("/{id}/role", h.User.UpdateRole)
				r.Put("/{id}/password", h.User.ChangePassword)
				r.Patch("/{id}/deactivate", h.User.Deactivate)
			})

			r.Route("/branches", func(r chi.Router) {
				r.Get("/", h.Branch.List)
				r.Get("/{id}", h.Branch.GetByID)
				r.Group(func(r chi.Router) {
					r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner))
					r.Post("/", h.Branch.Create)
					r.Patch("/{id}/deactivate", h.Branch.Deactivate)
				})
			})

			r.Route("/devices", func(r chi.Router) {
				r.Get("/", h.Device.List)
				r.Group(func(r chi.Router) {
					r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner, domain.RoleBranchManager))
					r.Post("/register", h.Device.Register)
					r.Post("/heartbeat", h.Device.Heartbeat)
					r.Patch("/{id}/deactivate", h.Device.Deactivate)
				})
			})

			r.Route("/products", func(r chi.Router) {
				r.Get("/", h.Product.List)
				r.Get("/{id}", h.Product.GetByID)
				r.Group(func(r chi.Router) {
					r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner, domain.RoleBranchManager))
					r.Post("/", h.Product.Create)
					r.Put("/{id}", h.Product.Update)
					r.Patch("/{id}/deactivate", h.Product.Deactivate)
				})
			})

			r.Route("/inventory", func(r chi.Router) {
				r.Get("/", h.Inventory.List)
				r.Post("/adjust", h.Inventory.Adjust)
			})

			r.Post("/sync/events", h.Sync.IngestEvents)
			r.Get("/events/stream", h.SSE.Stream)

			r.Get("/sales", h.Sale.List)
			r.Get("/reports/daily-summary", h.Sale.DailySummary)

			r.Route("/subscription", func(r chi.Router) {
				r.Get("/", h.Subscription.Get)
				r.Group(func(r chi.Router) {
					r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner))
					r.Put("/", h.Subscription.Update)
				})
			})

			// Activity log
			r.Route("/activity", func(r chi.Router) {
				r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner, domain.RoleBranchManager))
				r.Get("/", h.Activity.List)
			})

			// Receipts
			r.Post("/receipts/send", h.Receipt.Send)

			// Insights
			r.Get("/search", h.Insights.QuickSearch)
			r.Get("/insights/low-stock", h.Insights.LowStock)
			r.Get("/insights/dead-stock", h.Insights.DeadStock)
			r.Get("/insights/branch-comparison", h.Insights.BranchComparison)

			// Onboarding
			r.Route("/onboarding", func(r chi.Router) {
				r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner, domain.RoleBranchManager))
				r.Get("/", h.Onboarding.GetSummary)
				r.Put("/business-profile", h.Onboarding.UpdateBusinessProfile)
				r.Post("/recalculate", h.Onboarding.Recalculate)
			})

			// Imports
			r.Route("/imports", func(r chi.Router) {
				r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner, domain.RoleBranchManager))
				r.With(uploadLimiter.Middleware()).Post("/products", h.Import.Upload)
				r.Get("/", h.Import.ListJobs)
				r.Get("/{id}", h.Import.GetJob)
				r.Get("/{id}/rows", h.Import.GetRows)
				r.Post("/{id}/commit", h.Import.Commit)
			})

			// WhatsApp
			r.Route("/whatsapp", func(r chi.Router) {
				r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner))
				r.Get("/config", h.WhatsApp.GetConfig)
				r.Put("/config", h.WhatsApp.UpdateConfig)
				r.Post("/recipients", h.WhatsApp.AddRecipient)
				r.Get("/recipients", h.WhatsApp.ListRecipients)
				r.Put("/recipients/{id}", h.WhatsApp.UpdateRecipient)
				r.Patch("/recipients/{id}/deactivate", h.WhatsApp.DeactivateRecipient)
				r.Put("/report-settings", h.WhatsApp.UpdateReportSettings)
				r.With(sendLimiter.Middleware()).Post("/test-send", h.WhatsApp.TestSend)
				r.Post("/send-summary", h.WhatsApp.SendSummaryNow)
			})

			// Billing - owner endpoints
			r.Route("/billing/requests", func(r chi.Router) {
				r.Use(middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleOwner))
				r.Post("/", h.Billing.CreateRequest)
				r.Get("/", h.Billing.ListTenantRequests)
				r.Get("/{id}", h.Billing.GetTenantRequest)
			})

			// Admin - superadmin only
			r.Route("/admin", func(r chi.Router) {
				r.Use(middleware.RequireRole(domain.RoleSuperAdmin))

				r.Get("/overview", h.Admin.Overview)
				r.Get("/tenants", h.Admin.ListTenants)
				r.Get("/tenants/{id}", h.Admin.GetTenantDetail)
				r.Get("/devices", h.Admin.ListDevices)
				r.Get("/sync-events", h.Admin.ListSyncEvents)

				r.Get("/onboarding/summary", h.Onboarding.AdminSummary)
				r.Get("/tenants/{id}/onboarding", h.Onboarding.AdminTenantOnboarding)

				r.Get("/imports", h.Import.AdminListJobs)
				r.Get("/imports/{id}", h.Import.AdminGetJob)

				r.Get("/whatsapp/configs", h.WhatsApp.AdminListConfigs)
				r.Get("/whatsapp/messages", h.WhatsApp.AdminListMessages)

				// Super admin impersonation (support)
				r.Post("/impersonate/{tenant_id}/{user_id}", h.Impersonate.LoginAs)

				r.Route("/billing/requests", func(r chi.Router) {
					r.Get("/", h.Billing.AdminListRequests)
					r.Get("/{id}", h.Billing.AdminGetRequest)
					r.Patch("/{id}/mark-paid", h.Billing.AdminMarkPaid)
					r.Patch("/{id}/reject", h.Billing.AdminReject)
				})

				r.Patch("/subscriptions/{tenant_id}/deactivate", h.Billing.AdminDeactivateSubscription)
			})
		})
	})

	return r
}
