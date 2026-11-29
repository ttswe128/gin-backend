package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/shopspring/decimal"
	"github.com/ttswe128/gin-backend/internal/config"
	"github.com/ttswe128/gin-backend/internal/dto"
	"github.com/ttswe128/gin-backend/internal/handler"
	"github.com/ttswe128/gin-backend/internal/observability"
	"github.com/ttswe128/gin-backend/internal/repository"
	"github.com/ttswe128/gin-backend/internal/router"
	"github.com/ttswe128/gin-backend/internal/service"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := observability.NewLogger(os.Stdout, observability.ParseLevel(cfg.LogLevel), cfg.ServiceName)
	slog.SetDefault(logger)

	gin.SetMode(cfg.GinMode)
	decimal.MarshalJSONWithoutQuotes = true // prices are JSON numbers
	if err := dto.RegisterValidations(binding.Validator.Engine().(*validator.Validate)); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	pool, err := repository.NewPool(ctx, repository.PoolConfig{
		URL:             cfg.DatabaseURL,
		MaxConns:        cfg.DBPoolMaxSize,
		MinIdleConns:    cfg.DBPoolMinIdle,
		ApplicationName: cfg.ServiceName,
		ConnectTimeout:  cfg.DBAcquireTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	productService := service.NewProductService(
		repository.NewDB(pool, cfg.DBAcquireTimeout),
		repository.NewProductRepository(),
		repository.NewCategoryRepository(),
	)
	metrics := observability.NewMetrics(pool)
	engine := router.New(router.Deps{
		Logger:         logger,
		Metrics:        metrics,
		MetricsHandler: metrics.Handler(),
		Products:       handler.NewProductHandler(productService),
		Categories:     handler.NewCategoryProductHandler(productService),
		Health:         handler.NewHealthHandler(pool),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.ServerPort,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	logger.Info("server started", "port", cfg.ServerPort, "gomaxprocs", runtime.GOMAXPROCS(0))

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down, waiting for active requests")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("graceful shutdown did not complete", "error", err)
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	logger.Info("shutdown complete")
	return nil
}

func healthcheck() int {
	port := os.Getenv("SERVER_PORT")
	if port == "" {
		port = "8080"
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/health/readiness")
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
