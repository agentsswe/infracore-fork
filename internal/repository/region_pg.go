package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type regionRepo struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewRegionRepository(db *pgxpool.Pool, logger *zap.Logger) domain.RegionRepository {
	return &regionRepo{db: db, logger: logger}
}

func (r *regionRepo) Create(ctx context.Context, region *domain.Region) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	region.CreatedAt = now
	region.UpdatedAt = now

	query := `INSERT INTO regions (slug, name, location, region_area, enabled, created_at, updated_at)
              VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING uuid`

	r.logger.Debug("Executing create region query",
		zap.String("slug", region.Slug),
		zap.String("name", region.Name),
		zap.String("location", region.Location),
		zap.String("region_area", region.RegionArea),
		zap.Bool("enabled", region.Enabled))

	err := r.db.QueryRow(ctx, query,
		region.Slug, region.Name, region.Location, region.RegionArea, region.Enabled, region.CreatedAt, region.UpdatedAt).Scan(&region.UUID)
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

func (r *regionRepo) Delete(ctx context.Context, uuid uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	query := `DELETE FROM regions WHERE uuid = $1`

	r.logger.Debug("Executing delete region query", zap.String("uuid", uuid.String()))

	_, err := r.db.Exec(ctx, query, uuid)
	if err != nil {
		r.logger.Error("Failed to delete region",
			zap.String("uuid", uuid.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Region deleted successfully", zap.String("uuid", uuid.String()))

	return nil
}

func (r *regionRepo) FindByUUID(ctx context.Context, uuid uuid.UUID) (*domain.Region, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	region := &domain.Region{}
	query := `SELECT uuid, slug, name, location, region_area, enabled, created_at, updated_at 
              FROM regions WHERE uuid = $1 LIMIT 1`

	r.logger.Debug("Executing find region by UUID query", zap.String("uuid", uuid.String()))

	err := r.db.QueryRow(ctx, query, uuid).Scan(
		&region.UUID, &region.Slug, &region.Name, &region.Location, &region.RegionArea, &region.Enabled,
		&region.CreatedAt, &region.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		r.logger.Warn("Region not found", zap.String("uuid", uuid.String()))

		return nil, domain.ErrRegionNotFound
	} else if err != nil {
		r.logger.Error("Failed to find region",
			zap.String("uuid", uuid.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Region found",
		zap.String("uuid", uuid.String()),
		zap.String("slug", region.Slug),
		zap.String("name", region.Name))

	return region, nil
}

func (r *regionRepo) Update(ctx context.Context, region *domain.Region) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	region.UpdatedAt = time.Now()

	query := `UPDATE regions 
              SET slug = $1, name = $2, location = $3, region_area = $4, enabled = $5, updated_at = $6
              WHERE uuid = $7`

	r.logger.Debug("Executing update region query",
		zap.String("uuid", region.UUID.String()),
		zap.String("slug", region.Slug),
		zap.String("name", region.Name),
		zap.String("location", region.Location),
		zap.String("region_area", region.RegionArea),
		zap.Bool("enabled", region.Enabled))

	_, err := r.db.Exec(ctx, query,
		region.Slug, region.Name, region.Location, region.RegionArea, region.Enabled,
		region.UpdatedAt, region.UUID)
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

	var (
		query string
		args  []any
	)

	if enabled != nil {
		query = `SELECT uuid, slug, name, location, region_area, enabled, created_at, updated_at 
                 FROM regions 
                 WHERE enabled = $1
                 ORDER BY created_at DESC
                 LIMIT $2 OFFSET $3`
		args = []any{*enabled, limit, offset}
	} else {
		query = `SELECT uuid, slug, name, location, region_area, enabled, created_at, updated_at 
                 FROM regions 
                 ORDER BY created_at DESC
                 LIMIT $1 OFFSET $2`
		args = []any{limit, offset}
	}

	r.logger.Debug("Executing list regions query",
		zap.Int("limit", limit),
		zap.Int("offset", offset),
		zap.Any("enabled", enabled))

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		r.logger.Error("Failed to list regions",
			zap.Int("limit", limit),
			zap.Int("offset", offset),
			zap.Error(err))

		return nil, err
	}
	defer rows.Close()

	var regions []*domain.Region
	for rows.Next() {
		region := &domain.Region{}

		err := rows.Scan(
			&region.UUID, &region.Slug, &region.Name, &region.Location, &region.RegionArea, &region.Enabled,
			&region.CreatedAt, &region.UpdatedAt)
		if err != nil {
			r.logger.Error("Failed to scan region row", zap.Error(err))

			return nil, err
		}

		regions = append(regions, region)
	}

	err = rows.Err()
	if err != nil {
		r.logger.Error("Error iterating region rows", zap.Error(err))

		return nil, err
	}

	r.logger.Info("Regions listed successfully",
		zap.Int("count", len(regions)),
		zap.Int("limit", limit),
		zap.Int("offset", offset))

	return regions, nil
}
