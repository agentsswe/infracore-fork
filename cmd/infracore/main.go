package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/handler"
	"github.com/infradohq/infracore/internal/repository"
	"github.com/infradohq/infracore/internal/server"
	"github.com/infradohq/infracore/internal/service"
	"github.com/infradohq/infracore/internal/workload"
	"go.uber.org/zap"
	ctrl "sigs.k8s.io/controller-runtime"
	ctrlzap "sigs.k8s.io/controller-runtime/pkg/log/zap"
)

func main() {
	logger, err := zap.NewProduction()
	if err != nil {
		log.Fatalf("Failed to init logger: %v", err)
	}

	defer func() {
		_ = logger.Sync() // Ignore sync errors on shutdown
	}()

	// Set up controller-runtime logger to prevent "log.SetLogger(...) was never called" warning
	// This uses a separate Zap logger instance compatible with logr interface
	ctrl.SetLogger(ctrlzap.New(ctrlzap.UseFlagOptions(&ctrlzap.Options{
		Development: false,
	})))

	logger.Info(
		"Starting infracore",
		zap.String("version", Version),
		zap.String("revision", Revision),
		zap.String("build_date", BuildDate))
	_ = logger.Sync() // Flush immediately to see startup logs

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

	logger.Info("Database connection established")

	err = repository.AutoMigrate(ctx, db, logger)
	if err != nil {
		logger.Fatal("Failed to auto-migrate schema", zap.Error(err))
	}

	logger.Info("Database schema is up to date")

	// Initialize repositories
	userRepo := repository.NewUserRepository(db, logger)
	workspaceRepo := repository.NewWorkspaceRepository(db, logger)
	regionRepo := repository.NewRegionRepository(db, logger)
	seedClusterRepo := repository.NewSeedClusterRepository(db, logger)
	clusterRepo := repository.NewClusterRepository(db, logger)
	seedClusterPortRepo := repository.NewSeedClusterPortRepository(db, logger)
	clusterPlanRepo := repository.NewClusterPlanRepository(db, logger)
	clusterVersionRepo := repository.NewClusterVersionRepository(db, logger)
	scalingPolicyRepo := repository.NewScalingPolicyRepository(db, logger)

	// Initialize services
	validator := validator.New()
	authService := service.NewAuthService(userRepo, workspaceRepo, cfg.JWT.Secret, cfg.JWT.Expiry, cfg.JWT.RefreshExpiry, validator, logger)
	workspaceService := service.NewWorkspaceService(workspaceRepo, userRepo, logger)
	regionService := service.NewRegionService(regionRepo, logger)
	userService := service.NewUserService(userRepo, logger)
	planService := service.NewPlanService(clusterPlanRepo, logger)
	clusterVersionService := service.NewClusterVersionService(clusterVersionRepo, logger)
	scalingPolicyService := service.NewScalingPolicyService(scalingPolicyRepo, logger)

	// Initialize placement system components
	placementScorer := service.NewPlacementScorer(logger)

	// Initialize Kubernetes client builder and CAPI applier
	k8sClientBuilder, err := service.NewInClusterK8sClientBuilder(cfg.Kubernetes.SeedNamespaceTemplate, logger)
	if err != nil {
		logger.Fatal("Failed to initialize Kubernetes client builder", zap.Error(err))
	}

	capiApplier := service.NewCAPIApplierService(k8sClientBuilder, logger)

	workloadComposer, err := workload.NewComposer(cfg, k8sClientBuilder.RuntimeClient())
	if err != nil {
		logger.Fatal("Failed to initialize workload composer", zap.Error(err))
	}

	portAllocator := service.NewSeedPortAllocator(seedClusterPortRepo, clusterRepo, logger)

	// Initialize Headscale service
	headscaleService, err := service.NewHeadscaleService(cfg, k8sClientBuilder, logger)
	if err != nil {
		logger.Fatal("Failed to initialize Headscale service", zap.Error(err))
	}

	// Initialize k0s token service
	k0sTokenService := service.NewK0sTokenService(k8sClientBuilder, logger)

	// Initialize CIDR validator
	cidrValidator, err := service.NewCIDRValidator(cfg.Cluster.AllowedCIDRs)
	if err != nil {
		logger.Fatal("Failed to initialize CIDR validator", zap.Error(err))
	}

	logger.Info("Initialized CIDR validator", zap.Strings("allowed_cidrs", cidrValidator.AllowedCIDRs()))

	clusterService := service.NewClusterService(
		clusterRepo,
		seedClusterRepo,
		clusterPlanRepo,
		clusterVersionRepo,
		portAllocator,
		placementScorer,
		capiApplier,
		workloadComposer,
		headscaleService,
		cidrValidator,
		k8sClientBuilder,
		logger,
	)
	logger.Info("Initialized CAPI workload components",
		zap.String("seed_namespace_template", cfg.Kubernetes.SeedNamespaceTemplate))

	// Initialize handlers
	authHandler := handler.NewAuthHandler(authService, logger)
	userHandler := handler.NewUserHandler(userService, logger)
	workspaceHandler := handler.NewWorkspaceHandler(workspaceService, logger)
	regionHandler := handler.NewRegionHandler(regionService, logger)
	clusterHandler := handler.NewClusterHandler(
		clusterRepo,
		clusterService,
		clusterPlanRepo,
		userRepo,
		headscaleService,
		k0sTokenService,
		cfg.Kubernetes.Workload.Headscale.DomainTemplate,
		cfg.Kubernetes.Workload.DomainTemplate,
		logger,
	)
	planHandler := handler.NewPlanHandler(planService, logger)
	clusterVersionHandler := handler.NewClusterVersionHandler(clusterVersionService, logger)
	scalingPolicyHandler := handler.NewScalingPolicyHandler(scalingPolicyService, userRepo, logger)

	// Initialize and start the cluster status syncer
	statusSyncerConfig := service.StatusSyncerConfig{
		Enabled:             cfg.StatusSyncer.Enabled,
		SyncInterval:        cfg.StatusSyncer.SyncInterval,
		LockRefreshInterval: cfg.StatusSyncer.LockRefreshInterval,
		BatchSize:           cfg.StatusSyncer.BatchSize,
		MaxConcurrency:      cfg.StatusSyncer.MaxConcurrency,
	}
	statusSyncer := service.NewStatusSyncer(
		db,
		clusterRepo,
		clusterService,
		headscaleService,
		statusSyncerConfig,
		logger,
	)
	statusSyncer.Start(ctx)
	logger.Info("Started cluster status syncer",
		zap.Bool("enabled", statusSyncerConfig.Enabled),
		zap.Duration("sync_interval", statusSyncerConfig.SyncInterval),
		zap.Int("batch_size", statusSyncerConfig.BatchSize),
		zap.Int("max_concurrency", statusSyncerConfig.MaxConcurrency))

	srv := server.NewServer(logger, authHandler, userHandler, workspaceHandler, regionHandler, clusterHandler, planHandler, clusterVersionHandler, scalingPolicyHandler, regionService, cfg)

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

	// Stop the status syncer
	statusSyncer.Stop()

	// Close DB
	err = db.Close()
	if err != nil {
		logger.Error("Failed to close DB", zap.Error(err))
	} else {
		logger.Info("DB closed")
	}

	logger.Info("Shutdown complete")
}
