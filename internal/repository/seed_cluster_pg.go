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

type seedClusterRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

func NewSeedClusterRepository(db *bun.DB, logger *zap.Logger) domain.SeedClusterRepository {
	return &seedClusterRepo{db: db, logger: logger}
}

func (r *seedClusterRepo) Create(ctx context.Context, seedCluster *domain.SeedCluster) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	seedCluster.CreatedAt = now
	seedCluster.UpdatedAt = now

	r.logger.Debug("Creating seed cluster",
		zap.String("slug", seedCluster.Slug),
		zap.String("region_uuid", seedCluster.RegionUUID.String()))

	_, err := r.db.NewInsert().
		Model(seedCluster).
		ExcludeColumn("uuid", "clusters", "region").
		Returning("uuid").
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to create seed cluster",
			zap.String("slug", seedCluster.Slug),
			zap.Error(err))

		return err
	}

	r.logger.Info("Seed cluster created successfully",
		zap.String("uuid", seedCluster.UUID.String()),
		zap.String("slug", seedCluster.Slug))

	return nil
}

func (r *seedClusterRepo) Delete(ctx context.Context, seedUUID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Deleting seed cluster", zap.String("uuid", seedUUID.String()))

	res, err := r.db.NewDelete().
		Model((*domain.SeedCluster)(nil)).
		Where("uuid = ?", seedUUID).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to delete seed cluster",
			zap.String("uuid", seedUUID.String()),
			zap.Error(err))

		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		r.logger.Warn("Seed cluster not found", zap.String("uuid", seedUUID.String()))

		return domain.ErrSeedClusterNotFound
	}

	r.logger.Info("Seed cluster deleted successfully", zap.String("uuid", seedUUID.String()))

	return nil
}

func (r *seedClusterRepo) FindByUUID(ctx context.Context, seedUUID uuid.UUID) (*domain.SeedCluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	seedCluster := new(domain.SeedCluster)

	r.logger.Debug("Finding seed cluster by UUID", zap.String("uuid", seedUUID.String()))

	err := r.db.NewSelect().
		Model(seedCluster).
		Where("uuid = ?", seedUUID).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Seed cluster not found", zap.String("uuid", seedUUID.String()))

		return nil, domain.ErrSeedClusterNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find seed cluster",
			zap.String("uuid", seedUUID.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Seed cluster found",
		zap.String("uuid", seedCluster.UUID.String()),
		zap.String("slug", seedCluster.Slug))

	return seedCluster, nil
}

func (r *seedClusterRepo) FindBySlug(ctx context.Context, slug string) (*domain.SeedCluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	seedCluster := new(domain.SeedCluster)

	r.logger.Debug("Finding seed cluster by slug", zap.String("slug", slug))

	err := r.db.NewSelect().
		Model(seedCluster).
		Where("slug = ?", slug).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Seed cluster not found", zap.String("slug", slug))

		return nil, domain.ErrSeedClusterNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find seed cluster",
			zap.String("slug", slug),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Seed cluster found",
		zap.String("uuid", seedCluster.UUID.String()),
		zap.String("slug", slug))

	return seedCluster, nil
}

func (r *seedClusterRepo) List(ctx context.Context, limit, offset int, regionUUID *uuid.UUID) ([]*domain.SeedCluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing seed clusters",
		zap.Int("limit", limit),
		zap.Int("offset", offset),
		zap.Any("region_uuid", regionUUID))

	var seedClusters []*domain.SeedCluster

	query := r.db.NewSelect().
		Model(&seedClusters).
		OrderExpr("created_at DESC").
		Limit(limit).
		Offset(offset)

	if regionUUID != nil {
		query.Where("region_uuid = ?", *regionUUID)
	}

	err := query.Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list seed clusters",
			zap.Int("limit", limit),
			zap.Int("offset", offset),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Seed clusters listed successfully",
		zap.Int("count", len(seedClusters)))

	return seedClusters, nil
}

func (r *seedClusterRepo) ListActive(ctx context.Context, regionUUID *uuid.UUID) ([]*domain.SeedCluster, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing active seed clusters",
		zap.Any("region_uuid", regionUUID))

	var seedClusters []*domain.SeedCluster

	query := r.db.NewSelect().
		Model(&seedClusters).
		Relation("Region").
		Where("seed_cluster.enabled = ?", true).
		OrderExpr("cpu_allocated ASC")

	if regionUUID != nil {
		query.Where("region_uuid = ?", *regionUUID)
	}

	err := query.Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list active seed clusters",
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Active seed clusters listed successfully",
		zap.Int("count", len(seedClusters)))

	return seedClusters, nil
}

func (r *seedClusterRepo) Update(ctx context.Context, seedCluster *domain.SeedCluster) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	seedCluster.UpdatedAt = time.Now()

	r.logger.Debug("Updating seed cluster",
		zap.String("uuid", seedCluster.UUID.String()),
		zap.String("slug", seedCluster.Slug))

	_, err := r.db.NewUpdate().
		Model(seedCluster).
		ExcludeColumn("uuid", "created_at", "clusters", "region").
		WherePK().
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update seed cluster",
			zap.String("uuid", seedCluster.UUID.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Seed cluster updated successfully",
		zap.String("uuid", seedCluster.UUID.String()),
		zap.String("slug", seedCluster.Slug))

	return nil
}

func (r *seedClusterRepo) UpdateResources(ctx context.Context, seedUUID uuid.UUID, cpuAlloc, ramAlloc uint64) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Updating seed cluster resources",
		zap.String("uuid", seedUUID.String()),
		zap.Uint64("cpu", cpuAlloc),
		zap.Uint64("ram", ramAlloc))

	_, err := r.db.NewUpdate().
		Model((*domain.SeedCluster)(nil)).
		Set("cpu_allocated = ?", cpuAlloc).
		Set("ram_allocated = ?", ramAlloc).
		Set("updated_at = ?", time.Now()).
		Where("uuid = ?", seedUUID).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update seed cluster resources",
			zap.String("uuid", seedUUID.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Seed cluster resources updated",
		zap.String("uuid", seedUUID.String()))

	return nil
}

func (r *seedClusterRepo) IncrementAllocation(ctx context.Context, seedUUID uuid.UUID, cpuDelta, ramDelta uint64) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Incrementing seed cluster allocation",
		zap.String("uuid", seedUUID.String()),
		zap.Uint64("cpu_delta", cpuDelta),
		zap.Uint64("ram_delta", ramDelta))

	res, err := r.db.NewUpdate().
		Model((*domain.SeedCluster)(nil)).
		Set("cpu_allocated = cpu_allocated + ?", cpuDelta).
		Set("ram_allocated = ram_allocated + ?", ramDelta).
		Set("updated_at = ?", time.Now()).
		Where("uuid = ?", seedUUID).
		Where("cpu_allocated + ? <= cpu_capacity", cpuDelta).
		Where("ram_allocated + ? <= ram_capacity", ramDelta).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to increment seed cluster allocation",
			zap.String("uuid", seedUUID.String()),
			zap.Error(err))

		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		r.logger.Warn("Insufficient capacity or seed not found",
			zap.String("uuid", seedUUID.String()))

		return domain.ErrInsufficientCapacity
	}

	r.logger.Info("Seed cluster allocation incremented",
		zap.String("uuid", seedUUID.String()))

	return nil
}

func (r *seedClusterRepo) DecrementAllocation(ctx context.Context, seedUUID uuid.UUID, cpuDelta, ramDelta uint64) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Decrementing seed cluster allocation",
		zap.String("uuid", seedUUID.String()),
		zap.Uint64("cpu_delta", cpuDelta),
		zap.Uint64("ram_delta", ramDelta))

	_, err := r.db.NewUpdate().
		Model((*domain.SeedCluster)(nil)).
		Set("cpu_allocated = GREATEST(0, cpu_allocated - ?)", cpuDelta).
		Set("ram_allocated = GREATEST(0, ram_allocated - ?)", ramDelta).
		Set("updated_at = ?", time.Now()).
		Where("uuid = ?", seedUUID).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to decrement seed cluster allocation",
			zap.String("uuid", seedUUID.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Seed cluster allocation decremented",
		zap.String("uuid", seedUUID.String()))

	return nil
}
