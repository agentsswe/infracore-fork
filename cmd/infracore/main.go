package main

import (
	"context"
	"database/sql"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/database/postgres"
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
	defer logger.Sync()

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load config", zap.Error(err))
	}

	// Root context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	db, err := repository.NewDB(ctx, cfg.DB.DSN)
	if err != nil {
		logger.Fatal("Failed to connect to DB", zap.Error(err))
	}

	// Run migrations
	if err := runMigrations(cfg.DB.DSN); err != nil {
		logger.Fatal("Failed to run migrations", zap.Error(err))
	}

	userRepo := repository.NewUserRepository(db)
	validator := validator.New()
	authService := service.NewAuthService(userRepo, cfg.JWT.Secret, cfg.JWT.Expiry, validator)
	authHandler := handler.NewAuthHandler(authService)

	srv := server.NewServer(logger, authHandler, cfg.JWT.Secret)

	// Handle graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		logger.Info("Received shutdown signal, stopping...")

		// Create a context with timeout for shutdown
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()

		// Close DB connection
		if err := db.Close(shutdownCtx); err != nil {
			logger.Error("Failed to close DB", zap.Error(err))
		}

		// Cancel root context
		cancel()
	}()

	if err := srv.Run(cfg.Server.Port); err != nil {
		logger.Fatal("Server failed", zap.Error(err))
	}
}

func runMigrations(dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		return err
	}
	m, err := migrate.NewWithDatabaseInstance("file://migrations", "postgres", driver)
	if err != nil {
		return err
	}
	return m.Up()
}
