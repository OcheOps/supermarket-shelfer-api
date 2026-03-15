package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/google/uuid"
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
		fmt.Fprintf(os.Stderr, "seed error: %v\n", err)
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

	fmt.Println("=== Supermarket Shelfer OS - Demo Seed ===")
	fmt.Println()

	// Super admin
	sa, err := seedSuperAdmin(ctx, pool)
	if err != nil {
		return fmt.Errorf("seed super admin: %w", err)
	}
	if sa != nil {
		fmt.Println("  Super Admin")
		fmt.Printf("    Login: %s / %s\n\n", sa.email, sa.password)
	}

	// Tenant 1: Single branch
	t1, err := seedTenant(ctx, pool, tenantSpec{
		name:       "Pick and Pay Demo Single",
		tier:       domain.TierSingle,
		ownerEmail: "owner@single-demo.com",
		branches:   []branchSpec{{name: "Downtown Branch", code: "DT01"}},
		managers:   1,
		cashiers:   2,
		products:   demoProducts(),
		salesDays:  14,
	})
	if err != nil {
		return fmt.Errorf("seed tenant 1: %w", err)
	}
	printTenantInfo("Tenant 1 (Single)", t1)

	// Tenant 2: Multi branch
	t2, err := seedTenant(ctx, pool, tenantSpec{
		name:       "Pick and Pay Demo Multi",
		tier:       domain.TierMultiBranch,
		ownerEmail: "owner@multi-demo.com",
		branches: []branchSpec{
			{name: "Headquarters Branch", code: "HQ01"},
			{name: "Eastside Branch", code: "EAST"},
			{name: "Westside Branch", code: "WEST"},
		},
		managers: 3,
		cashiers: 6,
		products: demoProducts(),
		salesDays: 30,
	})
	if err != nil {
		return fmt.Errorf("seed tenant 2: %w", err)
	}
	printTenantInfo("Tenant 2 (Multi-Branch)", t2)

	fmt.Println("=== Seed complete ===")
	return nil
}

type tenantSpec struct {
	name       string
	tier       domain.SubscriptionTier
	ownerEmail string
	branches   []branchSpec
	managers   int
	cashiers   int
	products   []productSpec
	salesDays  int
}

type branchSpec struct {
	name string
	code string
}

type productSpec struct {
	sku       string
	barcode   string
	name      string
	category  string
	basePrice float64
	costPrice float64
	stock     int
}

type tenantResult struct {
	tenantID   uuid.UUID
	ownerEmail string
	password   string
}

func seedTenant(ctx context.Context, pool *pgxpool.Pool, spec tenantSpec) (*tenantResult, error) {
	now := timeutil.Now()
	tenantID := id.New()
	password := "demo1234"

	// Check idempotency: skip if tenant name already exists
	var exists bool
	pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tenants WHERE name = $1)`, spec.name).Scan(&exists)
	if exists {
		fmt.Printf("  [skip] tenant %q already exists\n", spec.name)
		return &tenantResult{tenantID: tenantID, ownerEmail: spec.ownerEmail, password: password}, nil
	}

	tenantRepo := repository.NewTenantRepository(pool)
	userRepo := repository.NewUserRepository(pool)
	branchRepo := repository.NewBranchRepository(pool)
	deviceRepo := repository.NewDeviceRepository(pool)
	productRepo := repository.NewProductRepository(pool)
	invRepo := repository.NewInventoryRepository(pool)
	saleRepo := repository.NewSaleRepository(pool)

	// Tenant
	if err := tenantRepo.Create(ctx, &domain.Tenant{ID: tenantID, Name: spec.name, CreatedAt: now, UpdatedAt: now}); err != nil {
		return nil, fmt.Errorf("create tenant: %w", err)
	}

	// Subscription
	maxB, maxU, features := domain.DefaultSubscription(spec.tier)
	featJSON, _ := json.Marshal(features)
	pool.Exec(ctx,
		`INSERT INTO subscriptions (id, tenant_id, tier, status, max_branches, max_users, features_json, created_at, updated_at) VALUES ($1,$2,$3,'active',$4,$5,$6,$7,$8)`,
		id.New(), tenantID, spec.tier, maxB, maxU, featJSON, now, now,
	)

	// Owner
	hash, _ := auth.HashPassword(password)
	ownerID := id.New()
	userRepo.Create(ctx, &domain.User{
		ID: ownerID, TenantID: tenantID, Name: "Demo Owner", Email: spec.ownerEmail,
		PasswordHash: hash, Role: domain.RoleOwner, IsActive: true, CreatedAt: now, UpdatedAt: now,
	})

	// Branches + devices
	var branchIDs []uuid.UUID
	var deviceIDs []uuid.UUID
	for _, bs := range spec.branches {
		bid := id.New()
		branchRepo.Create(ctx, &domain.Branch{
			ID: bid, TenantID: tenantID, Name: bs.name, Code: bs.code,
			Address: fmt.Sprintf("%s, Demo City", bs.name), IsActive: true, CreatedAt: now, UpdatedAt: now,
		})
		branchIDs = append(branchIDs, bid)

		did := id.New()
		deviceRepo.Create(ctx, &domain.Device{
			ID: did, TenantID: tenantID, BranchID: bid,
			DeviceCode: fmt.Sprintf("POS-%s-01", bs.code), AppVersion: "1.0.0",
			IsActive: true, CreatedAt: now, UpdatedAt: now,
		})
		deviceIDs = append(deviceIDs, did)
	}

	// Staff
	var cashierIDs []uuid.UUID
	for i := 0; i < spec.managers; i++ {
		uid := id.New()
		userRepo.Create(ctx, &domain.User{
			ID: uid, TenantID: tenantID, Name: fmt.Sprintf("Manager %d", i+1),
			Email: fmt.Sprintf("manager%d@%s", i+1, spec.ownerEmail[6:]),
			PasswordHash: hash, Role: domain.RoleBranchManager, IsActive: true, CreatedAt: now, UpdatedAt: now,
		})
	}
	for i := 0; i < spec.cashiers; i++ {
		uid := id.New()
		userRepo.Create(ctx, &domain.User{
			ID: uid, TenantID: tenantID, Name: fmt.Sprintf("Cashier %d", i+1),
			Email: fmt.Sprintf("cashier%d@%s", i+1, spec.ownerEmail[6:]),
			PasswordHash: hash, Role: domain.RoleCashier, IsActive: true, CreatedAt: now, UpdatedAt: now,
		})
		cashierIDs = append(cashierIDs, uid)
	}
	if len(cashierIDs) == 0 {
		cashierIDs = append(cashierIDs, ownerID)
	}

	// Products + inventory
	var productIDs []uuid.UUID
	for _, ps := range spec.products {
		pid := id.New()
		productRepo.Create(ctx, &domain.Product{
			ID: pid, TenantID: tenantID, SKU: ps.sku, Barcode: ps.barcode,
			Name: ps.name, Category: ps.category, BasePrice: ps.basePrice, CostPrice: ps.costPrice,
			ReorderLevel: 10, IsActive: true, CreatedAt: now, UpdatedAt: now,
		})
		productIDs = append(productIDs, pid)

		for _, bid := range branchIDs {
			invRepo.UpsertQuantityLocked(ctx, tenantID, bid, pid, ps.stock)
		}
	}

	// Sales history
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	for day := 0; day < spec.salesDays; day++ {
		salesDate := now.AddDate(0, 0, -day)
		salesPerDay := 5 + rng.Intn(15) // 5-19 sales per day

		for s := 0; s < salesPerDay; s++ {
			branchIdx := rng.Intn(len(branchIDs))
			bid := branchIDs[branchIdx]
			did := deviceIDs[branchIdx]
			cashierIdx := rng.Intn(len(cashierIDs))

			saleID := id.New()
			itemCount := 1 + rng.Intn(5)
			var total float64

			for it := 0; it < itemCount; it++ {
				pidx := rng.Intn(len(productIDs))
				qty := 1 + rng.Intn(3)
				price := spec.products[pidx].basePrice
				lineTotal := price * float64(qty)
				total += lineTotal

				saleRepo.CreateItem(ctx, &domain.SaleItem{
					ID: id.New(), SaleID: saleID, ProductID: productIDs[pidx],
					Quantity: qty, UnitPrice: price, LineTotal: lineTotal, CreatedAt: salesDate,
				})
			}

			hour := 8 + rng.Intn(12)
			minute := rng.Intn(60)
			soldAt := time.Date(salesDate.Year(), salesDate.Month(), salesDate.Day(), hour, minute, 0, 0, time.UTC)

			methods := []string{"cash", "card", "mobile"}
			saleRepo.Create(ctx, &domain.Sale{
				ID: saleID, TenantID: tenantID, BranchID: bid, DeviceID: did,
				CashierID: cashierIDs[cashierIdx], ExternalSaleRef: fmt.Sprintf("DEMO-%s", saleID.String()[:8]),
				TotalAmount: total, PaymentMethod: methods[rng.Intn(3)],
				Status: domain.SaleCompleted, SoldAt: soldAt, CreatedAt: soldAt,
			})
		}
	}

	return &tenantResult{tenantID: tenantID, ownerEmail: spec.ownerEmail, password: password}, nil
}

type superAdminResult struct {
	email    string
	password string
}

func seedSuperAdmin(ctx context.Context, pool *pgxpool.Pool) (*superAdminResult, error) {
	email := "admin@shelfer.io"
	password := "admin1234"

	// Idempotency check
	var exists bool
	pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, email).Scan(&exists)
	if exists {
		fmt.Printf("  [skip] super admin %q already exists\n\n", email)
		return nil, nil
	}

	now := timeutil.Now()

	// Create a platform tenant for the super admin
	platformTenantID := id.New()
	tenantRepo := repository.NewTenantRepository(pool)
	if err := tenantRepo.Create(ctx, &domain.Tenant{
		ID: platformTenantID, Name: "Shelfer Platform", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, fmt.Errorf("create platform tenant: %w", err)
	}

	// Subscription for the platform tenant
	featJSON, _ := json.Marshal(map[string]bool{
		"whatsapp_summary": true, "advanced_reports": true,
		"branch_comparison": true, "cross_branch_search": true,
	})
	pool.Exec(ctx,
		`INSERT INTO subscriptions (id, tenant_id, tier, status, max_branches, max_users, features_json, created_at, updated_at)
		 VALUES ($1, $2, 'multi_branch', 'active', 100, 100, $3, $4, $5)`,
		id.New(), platformTenantID, featJSON, now, now,
	)

	// Super admin user
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	userRepo := repository.NewUserRepository(pool)
	if err := userRepo.Create(ctx, &domain.User{
		ID: id.New(), TenantID: platformTenantID, Name: "Super Admin",
		Email: email, PasswordHash: hash, Role: domain.RoleSuperAdmin,
		IsActive: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, fmt.Errorf("create super admin: %w", err)
	}

	return &superAdminResult{email: email, password: password}, nil
}

func printTenantInfo(label string, tr *tenantResult) {
	fmt.Printf("  %s\n", label)
	fmt.Printf("    Tenant ID: %s\n", tr.tenantID)
	fmt.Printf("    Login:     %s / %s\n", tr.ownerEmail, tr.password)
	fmt.Println()
}

func demoProducts() []productSpec {
	return []productSpec{
		{sku: "RICE-5KG", barcode: "6001000001", name: "Rice 5kg", category: "Grains", basePrice: 2500, costPrice: 2000, stock: 150},
		{sku: "RICE-10KG", barcode: "6001000002", name: "Rice 10kg", category: "Grains", basePrice: 4500, costPrice: 3800, stock: 80},
		{sku: "FLOUR-2KG", barcode: "6001000003", name: "Flour 2kg", category: "Grains", basePrice: 1200, costPrice: 900, stock: 200},
		{sku: "SUGAR-1KG", barcode: "6001000004", name: "Sugar 1kg", category: "Baking", basePrice: 800, costPrice: 600, stock: 300},
		{sku: "SALT-500G", barcode: "6001000005", name: "Salt 500g", category: "Seasoning", basePrice: 350, costPrice: 250, stock: 400},
		{sku: "OIL-1L", barcode: "6001000006", name: "Vegetable Oil 1L", category: "Cooking", basePrice: 1500, costPrice: 1200, stock: 120},
		{sku: "OIL-5L", barcode: "6001000007", name: "Vegetable Oil 5L", category: "Cooking", basePrice: 6500, costPrice: 5500, stock: 60},
		{sku: "MILK-1L", barcode: "6001000008", name: "Fresh Milk 1L", category: "Dairy", basePrice: 900, costPrice: 700, stock: 100},
		{sku: "BREAD-WH", barcode: "6001000009", name: "White Bread", category: "Bakery", basePrice: 450, costPrice: 300, stock: 80},
		{sku: "BREAD-BR", barcode: "6001000010", name: "Brown Bread", category: "Bakery", basePrice: 500, costPrice: 350, stock: 60},
		{sku: "EGGS-12", barcode: "6001000011", name: "Eggs (12 pack)", category: "Dairy", basePrice: 1200, costPrice: 900, stock: 90},
		{sku: "BUTTER-250G", barcode: "6001000012", name: "Butter 250g", category: "Dairy", basePrice: 1100, costPrice: 850, stock: 70},
		{sku: "TOMATO-1KG", barcode: "6001000013", name: "Tomatoes 1kg", category: "Produce", basePrice: 600, costPrice: 400, stock: 150},
		{sku: "ONION-1KG", barcode: "6001000014", name: "Onions 1kg", category: "Produce", basePrice: 500, costPrice: 350, stock: 200},
		{sku: "POTATO-2KG", barcode: "6001000015", name: "Potatoes 2kg", category: "Produce", basePrice: 700, costPrice: 500, stock: 180},
		{sku: "CHICKEN-1KG", barcode: "6001000016", name: "Chicken 1kg", category: "Meat", basePrice: 3500, costPrice: 2800, stock: 50},
		{sku: "BEEF-1KG", barcode: "6001000017", name: "Beef 1kg", category: "Meat", basePrice: 5500, costPrice: 4500, stock: 40},
		{sku: "PASTA-500G", barcode: "6001000018", name: "Pasta 500g", category: "Grains", basePrice: 650, costPrice: 450, stock: 250},
		{sku: "TUNA-CAN", barcode: "6001000019", name: "Tuna Can", category: "Canned", basePrice: 1800, costPrice: 1400, stock: 100},
		{sku: "BEANS-CAN", barcode: "6001000020", name: "Baked Beans Can", category: "Canned", basePrice: 700, costPrice: 500, stock: 160},
		{sku: "WATER-1.5L", barcode: "6001000021", name: "Water 1.5L", category: "Beverages", basePrice: 300, costPrice: 150, stock: 500},
		{sku: "SODA-2L", barcode: "6001000022", name: "Cola 2L", category: "Beverages", basePrice: 850, costPrice: 600, stock: 200},
		{sku: "JUICE-1L", barcode: "6001000023", name: "Orange Juice 1L", category: "Beverages", basePrice: 1200, costPrice: 900, stock: 80},
		{sku: "SOAP-BAR", barcode: "6001000024", name: "Bath Soap", category: "Personal Care", basePrice: 250, costPrice: 150, stock: 300},
		{sku: "DETERGENT-1KG", barcode: "6001000025", name: "Detergent 1kg", category: "Household", basePrice: 1500, costPrice: 1100, stock: 120},
	}
}
