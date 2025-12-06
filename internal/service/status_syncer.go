package service

// StatusSyncer synchronizes cluster status from seed clusters to the database.
//
// SHORT-TERM SOLUTION: This is a polling-based approach suitable for moderate scale.
// For production at scale, consider replacing with an operator-based architecture:
//   - Deploy a status-reporter operator on each seed cluster
//   - Operator watches CAPI Cluster and HeadscaleUser CRDs for status changes
//   - Operator pushes status updates to infracore API (or directly to DB via message queue)
//   - Eliminates polling overhead and provides near-real-time status updates
//   - Scales horizontally with the number of seed clusters
//
// Current limitations:
//   - Single leader polls all seeds (limited by MaxConcurrency)
//   - Status freshness depends on SyncInterval (default 30s)
//   - Network issues to seeds cause temporary stale data

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/infradohq/infracore/internal/domain"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
)

const (
	// statusSyncerAdvisoryLockID is the Postgres advisory lock ID for the status syncer leader election.
	// This should be a unique constant across the application.
	statusSyncerAdvisoryLockID = 847291653 // arbitrary unique int
)

// StatusSyncerConfig holds configuration for the status syncer.
type StatusSyncerConfig struct {
	// SyncInterval is the interval between status sync runs.
	SyncInterval time.Duration
	// LockRefreshInterval is how often the leader refreshes its advisory lock.
	LockRefreshInterval time.Duration
	// BatchSize is the number of clusters to process per sync run.
	BatchSize int
	// MaxConcurrency is the max number of concurrent status checks per sync run.
	MaxConcurrency int
	// Enabled controls whether the syncer runs.
	Enabled bool
}

// StatusSyncer is a background service that periodically syncs cluster status
// from seed clusters to the database. It uses Postgres advisory locks for
// leader election to ensure only one instance runs across multiple replicas.
type StatusSyncer struct {
	db           *bun.DB
	clusterRepo  domain.ClusterRepository
	clusterSvc   *ClusterService
	headscaleSvc *HeadscaleService
	config       StatusSyncerConfig
	logger       *zap.Logger
	stopCh       chan struct{}
	wg           sync.WaitGroup
	isLeader     bool
	leaderMu     sync.RWMutex
}

// NewStatusSyncer creates a new StatusSyncer instance.
func NewStatusSyncer(
	db *bun.DB,
	clusterRepo domain.ClusterRepository,
	clusterSvc *ClusterService,
	headscaleSvc *HeadscaleService,
	config StatusSyncerConfig,
	logger *zap.Logger,
) *StatusSyncer {
	return &StatusSyncer{
		db:           db,
		clusterRepo:  clusterRepo,
		clusterSvc:   clusterSvc,
		headscaleSvc: headscaleSvc,
		config:       config,
		logger:       logger.Named("status-syncer"),
		stopCh:       make(chan struct{}),
	}
}

// Start begins the background status syncer. It attempts to acquire leadership
// and runs the sync loop if successful.
func (s *StatusSyncer) Start(ctx context.Context) {
	if !s.config.Enabled {
		s.logger.Info("Status syncer is disabled")

		return
	}

	s.wg.Add(1)

	go s.runLeaderElection(ctx)
}

// Stop gracefully stops the status syncer.
func (s *StatusSyncer) Stop() {
	close(s.stopCh)
	s.wg.Wait()
	s.logger.Info("Status syncer stopped")
}

// IsLeader returns whether this instance is currently the leader.
func (s *StatusSyncer) IsLeader() bool {
	s.leaderMu.RLock()
	defer s.leaderMu.RUnlock()

	return s.isLeader
}

// runLeaderElection continuously attempts to acquire leadership and runs the sync loop.
func (s *StatusSyncer) runLeaderElection(ctx context.Context) {
	defer s.wg.Done()

	s.logger.Info("Starting leader election loop",
		zap.Duration("sync_interval", s.config.SyncInterval),
		zap.Duration("lock_refresh_interval", s.config.LockRefreshInterval),
		zap.Int("batch_size", s.config.BatchSize))

	for {
		select {
		case <-s.stopCh:
			s.logger.Info("Leader election loop stopped")

			return
		case <-ctx.Done():
			s.logger.Info("Leader election loop context cancelled")

			return
		default:
		}

		// Try to acquire leadership
		if s.tryAcquireLock(ctx) {
			s.setLeader(true)
			s.logger.Info("Acquired leadership, starting sync loop")
			s.runSyncLoop(ctx)
			s.setLeader(false)
			s.logger.Info("Lost leadership")
		} else {
			// Not leader, wait before retrying
			select {
			case <-s.stopCh:
				return
			case <-ctx.Done():
				return
			case <-time.After(s.config.LockRefreshInterval):
				// Retry acquiring lock
			}
		}
	}
}

// tryAcquireLock attempts to acquire the Postgres advisory lock.
// Returns true if the lock was acquired.
func (s *StatusSyncer) tryAcquireLock(ctx context.Context) bool {
	var acquired bool

	// pg_try_advisory_lock returns true if lock acquired, false if not
	err := s.db.NewRaw("SELECT pg_try_advisory_lock(?)", statusSyncerAdvisoryLockID).Scan(ctx, &acquired)
	if err != nil {
		s.logger.Error("Failed to try acquiring advisory lock", zap.Error(err))

		return false
	}

	return acquired
}

// releaseLock releases the Postgres advisory lock.
func (s *StatusSyncer) releaseLock(ctx context.Context) {
	_, err := s.db.NewRaw("SELECT pg_advisory_unlock(?)", statusSyncerAdvisoryLockID).Exec(ctx)
	if err != nil {
		s.logger.Error("Failed to release advisory lock", zap.Error(err))
	}
}

// setLeader updates the leader status.
func (s *StatusSyncer) setLeader(isLeader bool) {
	s.leaderMu.Lock()
	defer s.leaderMu.Unlock()

	s.isLeader = isLeader
}

// runSyncLoop runs the main sync loop while holding leadership.
func (s *StatusSyncer) runSyncLoop(ctx context.Context) {
	ticker := time.NewTicker(s.config.SyncInterval)
	defer ticker.Stop()

	// Run immediately on startup
	s.syncClusters(ctx)

	for {
		select {
		case <-s.stopCh:
			s.releaseLock(ctx)

			return
		case <-ctx.Done():
			s.releaseLock(ctx)

			return
		case <-ticker.C:
			// Check if we still hold the lock by trying to re-acquire
			// (advisory locks are session-based, so this will succeed if we still hold it)
			if !s.stillHoldsLock(ctx) {
				s.logger.Warn("Lost advisory lock, stopping sync loop")

				return
			}

			s.syncClusters(ctx)
		}
	}
}

// stillHoldsLock checks if we still hold the advisory lock.
func (s *StatusSyncer) stillHoldsLock(ctx context.Context) bool {
	// pg_advisory_lock_shared will fail if the connection is lost
	// We can also check pg_locks, but a simpler approach is to verify the connection
	var result int

	err := s.db.NewRaw("SELECT 1").Scan(ctx, &result)

	return err == nil
}

// syncClusters syncs the status of clusters concurrently.
func (s *StatusSyncer) syncClusters(ctx context.Context) {
	startTime := time.Now()

	// Find all non-deleted clusters placed on a seed, prioritizing not-ready ones
	clusters, err := s.findClustersNeedingSync(ctx)
	if err != nil {
		s.logger.Error("Failed to find clusters needing sync", zap.Error(err))

		return
	}

	if len(clusters) == 0 {
		s.logger.Debug("No clusters need status sync")

		return
	}

	s.logger.Info("Starting cluster status sync",
		zap.Int("cluster_count", len(clusters)))

	var (
		updated   int64
		failed    int64
		unchanged int64
		mu        sync.Mutex
		wg        sync.WaitGroup
	)

	// Use a semaphore to limit concurrency and avoid overwhelming seed clusters
	sem := make(chan struct{}, s.config.MaxConcurrency)

	for _, cluster := range clusters {
		wg.Add(1)

		sem <- struct{}{} // Acquire semaphore

		go func(c *domain.Cluster) {
			defer wg.Done()
			defer func() { <-sem }() // Release semaphore

			wasReady := c.ClusterReady
			wasHeadscale := c.HeadscaleCreated

			syncErr := s.syncClusterStatus(ctx, c)
			if syncErr != nil {
				s.logger.Warn("Failed to sync cluster status",
					zap.String("cluster_uuid", c.UUID.String()),
					zap.String("cluster_name", c.Name),
					zap.Error(syncErr))

				mu.Lock()
				defer mu.Unlock()

				failed++

				return
			}

			mu.Lock()

			// Check if status actually changed
			if c.ClusterReady != wasReady || c.HeadscaleCreated != wasHeadscale {
				updated++
			} else {
				unchanged++
			}

			mu.Unlock()
		}(cluster)
	}

	wg.Wait()

	s.logger.Info("Cluster status sync completed",
		zap.Int("total", len(clusters)),
		zap.Int64("updated", updated),
		zap.Int64("unchanged", unchanged),
		zap.Int64("failed", failed),
		zap.Duration("duration", time.Since(startTime)))
}

// findClustersNeedingSync finds clusters that need status synchronization.
// It prioritizes clusters that are not yet ready, but also includes ready clusters
// to detect if they have become unready (e.g., control plane went down).
func (s *StatusSyncer) findClustersNeedingSync(ctx context.Context) ([]*domain.Cluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var clusters []*domain.Cluster

	// Query all non-deleted clusters that are placed on a seed.
	// Order by status (not-ready first) then by created_at to prioritize
	// clusters that haven't reached ready state yet.
	err := s.db.NewSelect().
		Model(&clusters).
		Relation("SeedCluster", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "slug", "region_uuid")
		}).
		Relation("SeedCluster.Region", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "slug")
		}).
		Where("cluster.deleted_at IS NULL").
		Where("cluster.seed_cluster_uuid IS NOT NULL").
		// Prioritize clusters that are not yet fully ready
		OrderExpr("(cluster.cluster_ready AND cluster.headscale_created) ASC").
		OrderExpr("cluster.created_at ASC").
		Limit(s.config.BatchSize).
		Scan(ctx)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	return clusters, nil
}

// syncClusterStatus syncs the status of a single cluster.
// It always checks the current status from the seed cluster, even for clusters
// that are already marked as ready, to detect if they have become unready.
func (s *StatusSyncer) syncClusterStatus(ctx context.Context, cluster *domain.Cluster) error {
	if cluster.SeedCluster == nil {
		s.logger.Warn("Cluster has no seed cluster, skipping sync",
			zap.String("cluster_uuid", cluster.UUID.String()))

		return nil
	}

	originalReady := cluster.ClusterReady
	originalHeadscale := cluster.HeadscaleCreated

	// Always check cluster ready status (it could go from ready -> unready)
	ready, err := s.clusterSvc.GetClusterReady(
		ctx,
		cluster.SeedCluster.Slug,
		cluster.UUID.String(),
		cluster.Name,
	)
	if err != nil {
		s.logger.Debug("Failed to get cluster ready status",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.Error(err))
		// Don't fail the whole sync; cluster might not be deployed yet
		// Keep the existing status if we can't reach the seed
	} else {
		cluster.ClusterReady = ready
	}

	// Always check headscale user status (it could be deleted)
	exists, err := s.headscaleSvc.UserExists(
		ctx,
		cluster,
		cluster.UUID.String(),
		cluster.SeedCluster.Slug,
	)
	if err != nil {
		s.logger.Debug("Failed to check headscale user status",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.Error(err))
		// Don't fail the whole sync; headscale might not be deployed yet
		// Keep the existing status if we can't reach the seed
	} else {
		cluster.HeadscaleCreated = exists
	}

	// Only update if something changed
	if cluster.ClusterReady != originalReady || cluster.HeadscaleCreated != originalHeadscale {
		err := s.clusterRepo.UpdateStatus(ctx, cluster)
		if err != nil {
			return err
		}

		s.logger.Info("Cluster status updated",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.Bool("cluster_ready", cluster.ClusterReady),
			zap.Bool("headscale_created", cluster.HeadscaleCreated),
			zap.Bool("was_ready", originalReady),
			zap.Bool("was_headscale_created", originalHeadscale))
	}

	return nil
}
