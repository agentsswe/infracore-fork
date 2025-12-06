package repository

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
)

type clusterRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

func NewClusterRepository(db *bun.DB, logger *zap.Logger) domain.ClusterRepository {
	return &clusterRepo{db: db, logger: logger}
}

func (r *clusterRepo) Create(ctx context.Context, cluster *domain.Cluster) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	cluster.CreatedAt = now
	cluster.UpdatedAt = now

	r.logger.Debug("Creating cluster",
		zap.String("name", cluster.Name),
		zap.String("workspace_uuid", cluster.WorkspaceUUID.String()))

	_, err := r.db.NewInsert().
		Model(cluster).
		ExcludeColumn("deleted_at").
		Returning("uuid").
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to create cluster",
			zap.String("name", cluster.Name),
			zap.Error(err))

		return err
	}

	r.logger.Info("Cluster created successfully",
		zap.String("uuid", cluster.UUID.String()),
		zap.String("name", cluster.Name))

	return nil
}

func (r *clusterRepo) FindByUUID(ctx context.Context, clusterUUID uuid.UUID) (*domain.Cluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cluster := new(domain.Cluster)

	r.logger.Debug("Finding cluster by UUID", zap.String("uuid", clusterUUID.String()))

	err := r.db.NewSelect().
		Model(cluster).
		Relation("Plan", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "name")
		}).
		Relation("ClusterVersion", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "name", "available")
		}).
		Relation("SeedCluster", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "slug", "region_uuid")
		}).
		Relation("SeedCluster.Region", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "slug")
		}).
		Where("cluster.uuid = ?", clusterUUID).
		Limit(1).
		Scan(ctx)

	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))

		return nil, domain.ErrClusterNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find cluster",
			zap.String("uuid", clusterUUID.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Cluster found",
		zap.String("uuid", cluster.UUID.String()),
		zap.String("name", cluster.Name))

	return cluster, nil
}

func (r *clusterRepo) FindByWorkspaceUUID(ctx context.Context, workspaceUUID uuid.UUID, opts domain.ClusterQueryOptions) ([]*domain.Cluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Finding clusters by workspace UUID",
		zap.String("workspace_uuid", workspaceUUID.String()),
		zap.Bool("include_deleted", opts.IncludeDeleted),
		zap.Bool("preload_plan", opts.PreloadPlan),
		zap.Bool("preload_seed_cluster", opts.PreloadSeedCluster))

	var clusters []*domain.Cluster

	query := r.db.NewSelect().
		Model(&clusters).
		Where("cluster.workspace_uuid = ?", workspaceUUID).
		OrderExpr("cluster.created_at DESC")

	if opts.PreloadPlan {
		query.Relation("Plan", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "name")
		})
	}

	if opts.PreloadClusterVersion {
		query.Relation("ClusterVersion", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "name", "available")
		})
	}

	if opts.PreloadSeedCluster {
		query.Relation("SeedCluster", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "slug", "region_uuid")
		})
		query.Relation("SeedCluster.Region", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("uuid", "slug")
		})
	}

	if !opts.IncludeDeleted {
		query.Where("cluster.deleted_at IS NULL")
	}

	err := query.Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to find clusters by workspace UUID",
			zap.String("workspace_uuid", workspaceUUID.String()),
			zap.Error(err))

		return nil, err
	}

	return clusters, nil
}

func (r *clusterRepo) FindBySeedClusterUUID(ctx context.Context, seedClusterUUID uuid.UUID, includeDeleted bool) ([]*domain.Cluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Finding clusters by seed cluster UUID",
		zap.String("seed_cluster_uuid", seedClusterUUID.String()),
		zap.Bool("include_deleted", includeDeleted))

	var clusters []*domain.Cluster

	query := r.db.NewSelect().
		Model(&clusters).
		Where("seed_cluster_uuid = ?", seedClusterUUID).
		OrderExpr("created_at DESC")

	if !includeDeleted {
		query.Where("deleted_at IS NULL")
	}

	err := query.Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to find clusters by seed cluster UUID",
			zap.String("seed_cluster_uuid", seedClusterUUID.String()),
			zap.Error(err))

		return nil, err
	}

	return clusters, nil
}

func (r *clusterRepo) FindWorkspaceUUID(ctx context.Context, clusterUUID uuid.UUID) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var workspaceUUID uuid.UUID

	r.logger.Debug("Resolving workspace UUID for cluster", zap.String("uuid", clusterUUID.String()))

	err := r.db.NewSelect().
		Model((*domain.Cluster)(nil)).
		Column("workspace_uuid").
		Where("uuid = ?", clusterUUID).
		Limit(1).
		Scan(ctx, &workspaceUUID)

	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Cluster not found while resolving workspace", zap.String("uuid", clusterUUID.String()))

		return uuid.Nil, domain.ErrClusterNotFound
	}

	if err != nil {
		r.logger.Error("Failed to resolve workspace for cluster",
			zap.String("uuid", clusterUUID.String()),
			zap.Error(err))

		return uuid.Nil, err
	}

	return workspaceUUID, nil
}

func (r *clusterRepo) Update(ctx context.Context, cluster *domain.Cluster) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cluster.UpdatedAt = time.Now()

	r.logger.Debug("Updating cluster",
		zap.String("uuid", cluster.UUID.String()),
		zap.String("name", cluster.Name))

	_, err := r.db.NewUpdate().
		Model(cluster).
		ExcludeColumn("uuid", "created_at", "deleted_at", "seed_cluster", "workspace", "plan", "cluster_version").
		WherePK().
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update cluster",
			zap.String("uuid", cluster.UUID.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Cluster updated successfully",
		zap.String("uuid", cluster.UUID.String()))

	return nil
}

func (r *clusterRepo) Delete(ctx context.Context, clusterUUID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()

	r.logger.Debug("Soft deleting cluster", zap.String("uuid", clusterUUID.String()))

	res, err := r.db.NewUpdate().
		Model((*domain.Cluster)(nil)).
		Set("deleted_at = ?", now).
		Set("updated_at = ?", now).
		Where("uuid = ?", clusterUUID).
		Where("deleted_at IS NULL").
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to delete cluster",
			zap.String("uuid", clusterUUID.String()),
			zap.Error(err))

		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		r.logger.Warn("Cluster not found or already deleted",
			zap.String("uuid", clusterUUID.String()))

		return domain.ErrClusterNotFound
	}

	r.logger.Info("Cluster deleted successfully", zap.String("uuid", clusterUUID.String()))

	return nil
}

func (r *clusterRepo) List(ctx context.Context, limit, offset int, includeDeleted bool) ([]*domain.Cluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing clusters",
		zap.Int("limit", limit),
		zap.Int("offset", offset),
		zap.Bool("include_deleted", includeDeleted))

	var clusters []*domain.Cluster

	query := r.db.NewSelect().
		Model(&clusters).
		OrderExpr("created_at DESC").
		Limit(limit).
		Offset(offset)

	if !includeDeleted {
		query.Where("deleted_at IS NULL")
	}

	err := query.Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list clusters",
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Clusters listed successfully",
		zap.Int("count", len(clusters)))

	return clusters, nil
}

func (r *clusterRepo) UpdateStatus(ctx context.Context, cluster *domain.Cluster) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Updating cluster status",
		zap.String("uuid", cluster.UUID.String()),
		zap.Bool("cluster_ready", cluster.ClusterReady),
		zap.Bool("headscale_created", cluster.HeadscaleCreated))

	res, err := r.db.NewUpdate().
		Model((*domain.Cluster)(nil)).
		Set("cluster_ready = ?", cluster.ClusterReady).
		Set("headscale_created = ?", cluster.HeadscaleCreated).
		Set("updated_at = ?", time.Now()).
		Where("uuid = ?", cluster.UUID).
		Where("deleted_at IS NULL").
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update cluster status",
			zap.String("uuid", cluster.UUID.String()),
			zap.Error(err))

		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		r.logger.Warn("Cluster not found for status update",
			zap.String("uuid", cluster.UUID.String()))

		return domain.ErrClusterNotFound
	}

	r.logger.Debug("Cluster status updated successfully",
		zap.String("uuid", cluster.UUID.String()),
		zap.Bool("cluster_ready", cluster.ClusterReady),
		zap.Bool("headscale_created", cluster.HeadscaleCreated))

	return nil
}
