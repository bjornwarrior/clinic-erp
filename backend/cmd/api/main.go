package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/username/project-erp/backend/internal/config"
	accountinghandler "github.com/username/project-erp/backend/internal/modules/accounting/handler"
	attendhandler "github.com/username/project-erp/backend/internal/modules/attendance/handler"
	deliveryhandler "github.com/username/project-erp/backend/internal/modules/delivery/handler"
	documentshandler "github.com/username/project-erp/backend/internal/modules/documents/handler"
	hrhandler "github.com/username/project-erp/backend/internal/modules/hr/handler"
	"github.com/username/project-erp/backend/internal/modules/iam"
	inventoryhandler "github.com/username/project-erp/backend/internal/modules/inventory/handler"
	inventoryrepository "github.com/username/project-erp/backend/internal/modules/inventory/repository"
	inventoryservice "github.com/username/project-erp/backend/internal/modules/inventory/service"
	"github.com/username/project-erp/backend/internal/modules/logs"
	"github.com/username/project-erp/backend/internal/modules/master"
	purchasinghandler "github.com/username/project-erp/backend/internal/modules/purchasing/handler"
	supplychainhandler "github.com/username/project-erp/backend/internal/modules/supplychain/handler"
	wastehandler "github.com/username/project-erp/backend/internal/modules/waste/handler"
	"github.com/username/project-erp/backend/internal/platform/database"
	"github.com/username/project-erp/backend/internal/shared/evidence"
	"github.com/username/project-erp/backend/internal/shared/response"
	"github.com/username/project-erp/backend/internal/shared/storage"
	"golang.org/x/time/rate"
)

type echoValidator struct {
	validator *validator.Validate
}

func (v *echoValidator) Validate(i interface{}) error {
	return v.validator.Struct(i)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg := config.MustLoad()

	objectStorage, err := storage.NewLocalStorage(cfg.StorageLocalRoot)
	if err != nil {
		slog.Error("gagal menyiapkan penyimpanan privat", "driver", cfg.StorageDriver, "root", cfg.StorageLocalRoot, "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbPool, err := database.NewPostgresPool(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("gagal terhubung ke database", "error", err)
		os.Exit(1)
	}
	defer dbPool.Close()

	if err := iam.SyncPermissions(ctx, dbPool); err != nil {
		slog.Error("gagal sinkronisasi permission registry", "error", err)
		os.Exit(1)
	}

	if err := iam.BootstrapInitialAdmin(ctx, dbPool, cfg); err != nil {
		slog.Error("gagal bootstrap initial super admin", "error", err)
		os.Exit(1)
	}

	e := echo.New()
	e.HideBanner = true
	e.Validator = &echoValidator{validator: validator.New()}

	e.Use(middleware.RequestID())
	e.Use(middleware.Recover())
	e.Use(middleware.Secure())
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:     cfg.CORSAllowedOrigins,
		AllowCredentials: true,
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowHeaders:     []string{echo.HeaderOrigin, echo.HeaderContentType, echo.HeaderAccept, echo.HeaderAuthorization, "X-Idempotency-Key", iam.HeaderOutletID},
		ExposeHeaders:    []string{"Content-Disposition", "Content-Length"},
	}))
	e.Use(middleware.BodyLimit(cfg.MaxRequestBodySize))
	e.Use(middleware.ContextTimeout(time.Duration(cfg.RequestTimeoutSeconds) * time.Second))
	e.Use(middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Store: middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
			Rate:      rate.Limit(cfg.RateLimitGlobalRPS),
			Burst:     cfg.RateLimitGlobalBurst,
			ExpiresIn: 3 * time.Minute,
		}),
		IdentifierExtractor: func(c echo.Context) (string, error) {
			return c.RealIP(), nil
		},
		ErrorHandler: func(c echo.Context, err error) error {
			return response.ErrorWithData(
				c,
				http.StatusForbidden,
				"Gagal mengidentifikasi alamat IP klien",
				map[string]string{"error_code": "RATE_LIMIT_IDENTIFIER_ERROR"},
				"RATE_LIMIT_IDENTIFIER_ERROR",
			)
		},
		DenyHandler: func(c echo.Context, identifier string, err error) error {
			return response.ErrorWithData(
				c,
				http.StatusTooManyRequests,
				"Terlalu banyak permintaan dari perangkat Anda. Silakan coba lagi beberapa saat.",
				map[string]string{"error_code": "RATE_LIMIT_EXCEEDED"},
				"RATE_LIMIT_EXCEEDED",
			)
		},
	}))

	v1 := e.Group("/api/v1")
	v1.GET("/health", func(c echo.Context) error {
		if err := dbPool.Ping(c.Request().Context()); err != nil {
			return response.JSON(c, http.StatusServiceUnavailable, "database tidak merespons", nil)
		}
		return response.JSON(c, http.StatusOK, "ERP API berjalan normal", map[string]string{
			"status": "healthy",
			"env":    cfg.AppEnv,
		})
	})

	iamService := iam.NewService(dbPool, cfg)
	iam.RegisterRoutes(v1, iamService)

	master.RegisterGeneratedRoutes(v1, dbPool, iamService)
	logs.RegisterGeneratedRoutes(v1, dbPool, iamService)
	accountinghandler.RegisterRoutes(v1, dbPool, iamService)
	documentsService := documentshandler.RegisterRoutes(v1, dbPool, iamService, objectStorage)
	documentsService.ConfigurePDFExport(cfg.GotenbergURL, time.Duration(cfg.GotenbergTimeoutSeconds)*time.Second)
	hrhandler.RegisterRoutes(v1, dbPool, iamService, documentsService)
	attendhandler.RegisterRoutes(v1, dbPool, iamService, documentsService)
	inventoryhandler.RegisterRoutes(v1, dbPool, iamService, documentsService)
	purchasinghandler.RegisterRoutes(v1, dbPool, iamService, documentsService)
	deliveryhandler.RegisterRoutes(v1, dbPool, iamService, documentsService)
	supplychainhandler.RegisterRoutes(v1, dbPool, iamService)
	wastehandler.RegisterRoutes(v1, dbPool, iamService, documentsService)
	evidence.RegisterRoutes(v1, iamService)

	// Reservation auto-release worker: expires stale stock locks every 5 minutes.
	inventoryService := inventoryservice.New(inventoryrepository.New(dbPool))
	go runReservationReleaser(ctx, inventoryService)

	// Static files for HR & Attendance uploads (avatars, clock photos, attachments). Served read-only
	// on both /uploads and /api/v1/uploads so Vite/nginx proxies and direct API URLs both work.
	e.Static("/uploads", "uploads")
	e.Static("/api/v1/uploads", "uploads")

	go func() {
		if err := e.Start(":" + cfg.AppPort); err != nil && err != http.ErrServerClosed {
			slog.Error("server berhenti mendadak", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("mematikan server secara aman (graceful shutdown)...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := e.Shutdown(shutdownCtx); err != nil {
		slog.Error("gagal melakukan graceful shutdown", "error", err)
	}
	slog.Info("server berhenti dengan bersih")
}

// runReservationReleaser releases expired stock reservations on a fixed 5-minute
// interval until the application context is cancelled.
func runReservationReleaser(ctx context.Context, svc *inventoryservice.Service) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			released, err := svc.ReleaseExpiredReservations(runCtx)
			cancel()
			if err != nil {
				slog.Warn("gagal melepas reservasi kedaluwarsa", "error", err)
				continue
			}
			if released > 0 {
				slog.Info("reservasi kedaluwarsa dilepas", "count", released)
			}
		}
	}
}
