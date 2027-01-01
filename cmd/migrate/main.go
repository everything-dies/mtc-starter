// Command migrate bootstraps PostgreSQL 17 roles/extensions (when configured)
// and applies platform and application migrations under a single advisory lock.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/everything-dies/mechanization-takes-command/platform/host"
	"github.com/everything-dies/mtc-starter/store/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

const bootstrapAppRoleSQL = `
DO $$
DECLARE
	app_pass text := current_setting('mtc.app_password', true);
BEGIN
	IF app_pass IS NULL OR app_pass = '' THEN
		RETURN;
	END IF;
	IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'service_contracts_app') THEN
		EXECUTE format(
			'CREATE ROLE service_contracts_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD %L',
			app_pass
		);
	ELSE
		EXECUTE format(
			'ALTER ROLE service_contracts_app WITH LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD %L',
			app_pass
		);
	END IF;
END
$$;
`

const seedDemoTenantsSQL = `
INSERT INTO public.tenants (id, name, region)
VALUES ('acme', 'Acme Corp', 'eu'), ('globex', 'Globex Corp', 'eu')
ON CONFLICT (id) DO NOTHING;
`

func main() {
	if err := run(); err != nil {
		slog.Error("migrate failed", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations complete")
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	migrateURL := resolveMigrateURL()
	if migrateURL == "" {
		return errors.New("migration database URL is required (set SC_MIGRATE_DATABASE_URL or SC_DATABASE_URL)")
	}

	if err := waitForPostgres(ctx, migrateURL, 30*time.Second); err != nil {
		return fmt.Errorf("wait for postgres: %w", err)
	}

	if err := bootstrapRoles(ctx, migrateURL, strings.TrimSpace(os.Getenv("SC_APP_PASSWORD"))); err != nil {
		return fmt.Errorf("database bootstrap: %w", err)
	}

	if err := host.RunMigrate(ctx, migrateURL, migrations.Files); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	if shouldSeedTenants() {
		if err := seedDemoTenants(ctx, migrateURL); err != nil {
			return fmt.Errorf("seed demo tenants: %w", err)
		}
		slog.Info("demo tenants ready", "tenants", []string{"acme", "globex"})
	}
	return nil
}

func resolveMigrateURL() string {
	if u := strings.TrimSpace(os.Getenv("SC_MIGRATE_DATABASE_URL")); u != "" {
		return u
	}
	return strings.TrimSpace(os.Getenv("SC_DATABASE_URL"))
}

func envBool(key string) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes"
}

func shouldSeedTenants() bool {
	return envBool("MTC_STARTER_SEED_TENANTS") || envBool("MTC_STARTER_STANDALONE")
}

func waitForPostgres(ctx context.Context, databaseURL string, maxWait time.Duration) error {
	deadline := time.Now().Add(maxWait)
	var lastErr error
	for {
		pool, err := pgxpool.New(ctx, databaseURL)
		if err == nil {
			pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			pingErr := pool.Ping(pingCtx)
			cancel()
			pool.Close()
			if pingErr == nil {
				return nil
			}
			lastErr = pingErr
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			return lastErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func bootstrapRoles(ctx context.Context, databaseURL, appPassword string) error {
	if appPassword == "" {
		return nil
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect bootstrap database: %w", err)
	}
	defer pool.Close()

	if _, extErr := pool.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS postgis WITH SCHEMA public"); extErr != nil {
		return fmt.Errorf("enable postgis extension: %w", extErr)
	}

	tx, txErr := pool.Begin(ctx)
	if txErr != nil {
		return fmt.Errorf("begin role bootstrap tx: %w", txErr)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, cfgErr := tx.Exec(ctx, "SELECT set_config('mtc.app_password', $1, true)", appPassword); cfgErr != nil {
		return fmt.Errorf("stage app role password: %w", cfgErr)
	}
	if _, roleErr := tx.Exec(ctx, bootstrapAppRoleSQL); roleErr != nil {
		return fmt.Errorf("ensure service_contracts_app role: %w", roleErr)
	}
	if commitErr := tx.Commit(ctx); commitErr != nil {
		return fmt.Errorf("commit role bootstrap: %w", commitErr)
	}
	slog.Info("bootstrapped postgis extension and service_contracts_app role")
	return nil
}

func seedDemoTenants(ctx context.Context, databaseURL string) error {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect seed database: %w", err)
	}
	defer pool.Close()

	if _, execErr := pool.Exec(ctx, seedDemoTenantsSQL); execErr != nil {
		return fmt.Errorf("seed demo tenants: %w", execErr)
	}
	return nil
}
