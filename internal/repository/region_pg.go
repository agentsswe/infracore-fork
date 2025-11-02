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

type regionRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

func NewRegionRepository(db *bun.DB, logger *zap.Logger) domain.RegionRepository {
	return &regionRepo{db: db, logger: logger}
}

func (r *regionRepo) Create(ctx context.Context, region *domain.Region) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	region.CreatedAt = now
	region.UpdatedAt = now

	r.logger.Debug("Creating region",
		zap.String("name", region.Name),
		zap.String("location", region.Location),
		zap.String("region_area", region.RegionArea),
		zap.Bool("enabled", region.Enabled))

	_, err := r.db.NewInsert().
		Model(region).
		ExcludeColumn("uuid").
		Returning("uuid").
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to create region",
			zap.String("name", region.Name),
			zap.Error(err))

		return err
	}

	r.logger.Info("Region created successfully",
		zap.String("slug", region.Slug),
		zap.String("name", region.Name),
		zap.String("region_uuid", region.UUID.String()))

	return nil
}

func (r *regionRepo) Delete(ctx context.Context, regionUUID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Deleting region", zap.String("uuid", regionUUID.String()))

	res, err := r.db.NewDelete().
		Model((*domain.Region)(nil)).
		Where("uuid = ?", regionUUID).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to delete region",
			zap.String("uuid", regionUUID.String()),
			zap.Error(err))

		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		r.logger.Warn("Region not found", zap.String("uuid", regionUUID.String()))

		return domain.ErrRegionNotFound
	}

	r.logger.Info("Region deleted successfully", zap.String("uuid", regionUUID.String()))

	return nil
}

func (r *regionRepo) FindByUUID(ctx context.Context, regionUUID uuid.UUID) (*domain.Region, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	region := new(domain.Region)

	r.logger.Debug("Finding region by UUID", zap.String("uuid", regionUUID.String()))

	err := r.db.NewSelect().
		Model(region).
		Where("uuid = ?", regionUUID).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Region not found", zap.String("uuid", regionUUID.String()))

		return nil, domain.ErrRegionNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find region",
			zap.String("uuid", regionUUID.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Region found",
		zap.String("uuid", region.UUID.String()),
		zap.String("name", region.Name))

	return region, nil
}

func (r *regionRepo) FindBySlug(ctx context.Context, slug string) (*domain.Region, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	region := new(domain.Region)

	r.logger.Debug("Finding region by slug", zap.String("slug", slug))

	err := r.db.NewSelect().
		Model(region).
		Where("slug = ?", slug).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Region not found", zap.String("slug", slug))

		return nil, domain.ErrRegionNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find region",
			zap.String("slug", slug),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Region found",
		zap.String("uuid", region.UUID.String()),
		zap.String("slug", region.Slug))

	return region, nil
}

func (r *regionRepo) Update(ctx context.Context, region *domain.Region) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	region.UpdatedAt = time.Now()

	r.logger.Debug("Updating region",
		zap.String("uuid", region.UUID.String()),
		zap.String("slug", region.Slug),
		zap.String("name", region.Name),
		zap.String("location", region.Location),
		zap.String("region_area", region.RegionArea),
		zap.Bool("enabled", region.Enabled))

	_, err := r.db.NewUpdate().
		Model(region).
		ExcludeColumn("uuid", "created_at").
		WherePK().
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update region",
			zap.String("uuid", region.UUID.String()),
			zap.String("name", region.Name),
			zap.Error(err))

		return err
	}

	r.logger.Info("Region updated successfully",
		zap.String("uuid", region.UUID.String()),
		zap.String("slug", region.Slug),
		zap.String("name", region.Name),
		zap.Bool("enabled", region.Enabled))

	return nil
}

func (r *regionRepo) List(ctx context.Context, limit, offset int, enabled *bool) ([]*domain.Region, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing regions",
		zap.Int("limit", limit),
		zap.Int("offset", offset),
		zap.Any("enabled", enabled))

	var regions []*domain.Region

	query := r.db.NewSelect().
		Model(&regions).
		OrderExpr("created_at DESC").
		Limit(limit).
		Offset(offset)

	if enabled != nil {
		query.Where("enabled = ?", *enabled)
	}

	err := query.Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list regions",
			zap.Int("limit", limit),
			zap.Int("offset", offset),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Regions listed successfully",
		zap.Int("count", len(regions)),
		zap.Int("limit", limit),
		zap.Int("offset", offset))

	return regions, nil
}
