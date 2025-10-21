package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/handler"
	"github.com/infradohq/infracore/internal/repository"
	"github.com/infradohq/infracore/internal/server"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

func main() {
	logger, err := zap.NewProduction()
	if err != nil {
		log.Fatalf("Failed to init logger: %v", err)
	}

	defer func() {
		err := logger.Sync()
		if err != nil {
			log.Fatalf("Failed to sync logger: %v", err)
		}
	}()

	logger.Info(
		"Starting infracore",
		zap.String("version", Version),
		zap.String("revision", Revision),
		zap.String("build_date", BuildDate))

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load config", zap.Error(err))
	}

	// Root context (not strictly needed anymore, but good if repos/services use it)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	db, err := repository.NewDB(ctx, cfg.DB.DSN)
	if err != nil {
		logger.Fatal("Failed to connect to DB", zap.Error(err))
	}

	// Run migrations
	err = runMigrations(cfg.DB.DSN, logger)
	if err != nil {
		logger.Fatal("Failed to run migrations", zap.Error(err))
	}

	userRepo := repository.NewUserRepository(db, logger)
	workspaceRepo := repository.NewWorkspaceRepository(db, logger)
	regionRepo := repository.NewRegionRepository(db, logger)
	validator := validator.New()
	authService := service.NewAuthService(userRepo, workspaceRepo, cfg.JWT.Secret, cfg.JWT.Expiry, cfg.JWT.RefreshExpiry, validator, logger)
	workspaceService := service.NewWorkspaceService(workspaceRepo, userRepo, logger)
	regionService := service.NewRegionService(regionRepo, logger)
	authHandler := handler.NewAuthHandler(authService, logger)
	userService := service.NewUserService(userRepo, logger)
	userHandler := handler.NewUserHandler(userService, logger)
	workspaceHandler := handler.NewWorkspaceHandler(workspaceService, logger)
	regionHandler := handler.NewRegionHandler(regionService, logger)

	srv := server.NewServer(logger, authHandler, userHandler, workspaceHandler, regionHandler, cfg)

	// Start server in background
	go func() {
		logger.Info("Starting HTTP server", zap.String("addr", cfg.Server.Addr))

		err := srv.Run()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("Server failed", zap.Error(err))
		}
	}()

	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	logger.Info("Received shutdown signal, stopping...")

	// Create shutdown context with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	// Stop accepting new requests, finish in-flight ones
	err = srv.Shutdown(shutdownCtx)
	if err != nil {
		logger.Error("Server shutdown failed", zap.Error(err))
	}

	// Close DB
	db.Close()
	logger.Info("DB closed")

	logger.Info("Shutdown complete")
}

func runMigrations(dsn string, logger *zap.Logger) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}

	defer func() {
		err := db.Close()
		if err != nil {
			logger.Error("Failed to close DB", zap.Error(err))
		}
	}()

	logger.Debug("Starting database migrations", zap.String("dsn", dsn))

	driver, err := pgx.WithInstance(db, &pgx.Config{})
	if err != nil {
		return err
	}

	m, err := migrate.NewWithDatabaseInstance("file://migrations", "postgres", driver)
	if err != nil {
		return err
	}

	err = m.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}

	logger.Info("Database migrations completed successfully")

	return nil
}
