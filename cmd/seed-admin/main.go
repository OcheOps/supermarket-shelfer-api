package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/supermarket-shelfer/shelfer-api/internal/auth"
	"github.com/supermarket-shelfer/shelfer-api/internal/config"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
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

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DB.DSN())
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	email := "oche@ocheverse.ng"
	password := "1234"

	// Check if already exists
	var exists bool
	pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, email).Scan(&exists)
	if exists {
		fmt.Printf("Super admin %q already exists\n", email)
		return nil
	}

	now := timeutil.Now()

	// Create platform tenant
	tenantID := id.New()
	tenantRepo := repository.NewTenantRepository(pool)
	if err := tenantRepo.Create(ctx, &domain.Tenant{
		ID: tenantID, Name: "Shelfer Platform", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return fmt.Errorf("create platform tenant: %w", err)
	}

	// Subscription
	featJSON, _ := json.Marshal(map[string]bool{
		"whatsapp_summary": true, "advanced_reports": true,
		"branch_comparison": true, "cross_branch_search": true,
	})
	pool.Exec(ctx,
		`INSERT INTO subscriptions (id, tenant_id, tier, status, max_branches, max_users, features_json, created_at, updated_at)
		 VALUES ($1, $2, 'multi_branch', 'active', 100, 100, $3, $4, $5)`,
		id.New(), tenantID, featJSON, now, now,
	)

	// Super admin user
	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	userRepo := repository.NewUserRepository(pool)
	if err := userRepo.Create(ctx, &domain.User{
		ID: id.New(), TenantID: tenantID, Name: "Oche",
		Email: email, PasswordHash: hash, Role: domain.RoleSuperAdmin,
		IsActive: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return fmt.Errorf("create super admin: %w", err)
	}

	fmt.Println("=== Super Admin Created ===")
	fmt.Printf("  Email: %s\n", email)
	fmt.Printf("  Password: %s\n", password)
	fmt.Println("===========================")

	return nil
}
