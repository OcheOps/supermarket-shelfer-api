package testutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// TestDB holds a connection pool and container reference for integration tests.
type TestDB struct {
	Pool      *pgxpool.Pool
	container testcontainers.Container
}

// SetupTestDB starts a PostgreSQL container and runs all migrations.
// Call Teardown() when done.
func SetupTestDB(ctx context.Context) (*TestDB, error) {
	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("shelfer_test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("start postgres container: %w", err)
	}

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("get connection string: %w", err)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("connect to test db: %w", err)
	}

	tdb := &TestDB{
		Pool:      pool,
		container: pgContainer,
	}

	if err := tdb.runMigrations(ctx); err != nil {
		tdb.Teardown(ctx)
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	return tdb, nil
}

// Teardown closes the pool and terminates the container.
func (tdb *TestDB) Teardown(ctx context.Context) {
	if tdb.Pool != nil {
		tdb.Pool.Close()
	}
	if tdb.container != nil {
		tdb.container.Terminate(ctx)
	}
}

// TruncateAll removes all data from all application tables in dependency order.
func (tdb *TestDB) TruncateAll(ctx context.Context) error {
	_, err := tdb.Pool.Exec(ctx, `
		TRUNCATE TABLE
			activity_logs,
			outbound_messages,
			whatsapp_report_settings,
			whatsapp_recipients,
			whatsapp_configs,
			import_job_rows,
			import_jobs,
			onboarding_checklist_items,
			onboarding_states,
			business_profiles,
			payment_requests,
			audit_logs,
			sync_events,
			sale_items,
			sales,
			inventory_movements,
			branch_inventory,
			refresh_tokens,
			devices,
			products,
			branches,
			users,
			subscriptions,
			tenants
		CASCADE
	`)
	return err
}

func (tdb *TestDB) runMigrations(ctx context.Context) error {
	migrationsDir := findMigrationsDir()

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("read migrations dir %s: %w", migrationsDir, err)
	}

	var upFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".up.sql") {
			upFiles = append(upFiles, e.Name())
		}
	}
	sort.Strings(upFiles)

	for _, f := range upFiles {
		sql, err := os.ReadFile(filepath.Join(migrationsDir, f))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", f, err)
		}
		if _, err := tdb.Pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("execute migration %s: %w", f, err)
		}
	}

	return nil
}

// findMigrationsDir walks up from this source file to find the project root migrations/.
func findMigrationsDir() string {
	_, thisFile, _, _ := runtime.Caller(0)
	dir := filepath.Dir(thisFile)

	for i := 0; i < 10; i++ {
		candidate := filepath.Join(dir, "migrations")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
		dir = filepath.Dir(dir)
	}

	// Fallback for when running from project root
	return "migrations"
}
