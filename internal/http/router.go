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
}

func NewRouter(h Handlers, jwtManager *auth.JWTManager, corsConfig middleware.CORSConfig, log *slog.Logger) http.Handler {
	r := chi.NewRouter()

	publicLimiter := middleware.NewRateLimiter(20, time.Minute)

	r.Use(middleware.RequestID)
	r.Use(middleware.CORS(corsConfig))
	r.Use(middleware.Logging(log))
	r.Use(middleware.Recover(log))

	r.Get("/health", h.Health.Check)

	r.Route("/api/v1", func(r chi.Router) {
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

			// SSE stream for real-time dashboard updates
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
		})
	})

	return r
}
