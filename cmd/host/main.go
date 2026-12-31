// Command host runs the mtc-starter HTTP service with adaptive AIMD load shedding
// (mtc-guard), OpenTelemetry metrics/tracing, and optional standalone showcase mode.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/everything-dies/mechanization-takes-command/platform/host"
	"github.com/everything-dies/mechanization-takes-command/platform/postgres"
	mtcguard "github.com/everything-dies/mtc-guard"
	"github.com/everything-dies/mtc-starter/app"
	"github.com/everything-dies/mtc-starter/service"
	"github.com/everything-dies/mtc-starter/store/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)

	var standalone *standaloneRuntime
	var err error
	if isStandalone() {
		standalone, err = startStandalone(ctx)
	}

	var settings host.Settings
	if err == nil {
		settings, err = host.FromEnv()
	}

	if err == nil {
		var dbPool atomic.Pointer[pgxpool.Pool]
		guard := mtcguard.New(mtcguard.Config{
			InitialLimit:   64,
			MinLimit:       8,
			MaxLimit:       256,
			BusyThreshold:  0.50,
			MaxTenantShare: 0.40,
			PoolSaturation: func() float64 {
				pool := dbPool.Load()
				if pool == nil {
					return 0
				}
				stat := pool.Stat()
				if stat.MaxConns() == 0 {
					return 0
				}
				return float64(stat.AcquiredConns()) / float64(stat.MaxConns())
			},
		})
		settings.OnPool = func(pool *pgxpool.Pool) { dbPool.Store(pool) }
		settings.RegisterMetrics = func(meter metric.Meter) (func(context.Context) error, error) {
			reg, regErr := guard.RegisterMetrics(meter)
			if regErr != nil || reg == nil {
				return nil, regErr
			}
			return func(context.Context) error { return reg.Unregister() }, nil
		}
		settings.WrapHandler = func(next http.Handler) http.Handler {
			return guard.Wrap(wrapPublicRoutes(next, standalone))
		}

		shutdownTracing, traceErr := initTracing(ctx, settings.Name, string(settings.Deployment.Environment))
		if traceErr != nil {
			err = fmt.Errorf("init OTLP tracing: %w", traceErr)
		} else {
			err = host.Run(
				ctx,
				settings,
				service.NewServiceWithServices,
				service.OutboxPolicies(),
				app.ConfiguredServices,
				postgres.WithMigrations(migrations.Files),
			)
			flushCtx, cancelFlush := context.WithTimeout(context.Background(), 5*time.Second)
			if flushErr := shutdownTracing(flushCtx); flushErr != nil {
				slog.Warn("failed to flush OTLP traces", "error", flushErr)
			}
			cancelFlush()
		}
	}

	stop()
	if standalone != nil {
		closeCtx, cancelClose := context.WithTimeout(context.Background(), 3*time.Second)
		_ = standalone.Close(closeCtx)
		cancelClose()
	}
	if err != nil {
		slog.Error("host stopped", "error", err)
		os.Exit(1)
	}
}
