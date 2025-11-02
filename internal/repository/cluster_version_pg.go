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

type clusterVersionRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

func NewClusterVersionRepository(db *bun.DB, logger *zap.Logger) domain.ClusterVersionRepository {
	return &clusterVersionRepo{
		db:     db,
		logger: logger,
	}
}

func (r *clusterVersionRepo) FindByUUID(ctx context.Context, id uuid.UUID) (*domain.ClusterVersion, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	version := new(domain.ClusterVersion)

	r.logger.Debug("Finding cluster version by UUID", zap.String("uuid", id.String()))

	err := r.db.NewSelect().
		Model(version).
		Where("uuid = ?", id).
		Limit(1).
		Scan(ctx)

	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Cluster version not found", zap.String("uuid", id.String()))

		return nil, domain.ErrClusterVersionNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find cluster version by UUID", zap.String("uuid", id.String()), zap.Error(err))

		return nil, err
	}

	return version, nil
}

func (r *clusterVersionRepo) FindByName(ctx context.Context, name string) (*domain.ClusterVersion, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	version := new(domain.ClusterVersion)

	r.logger.Debug("Finding cluster version by name", zap.String("name", name))

	err := r.db.NewSelect().
		Model(version).
		Where("name = ?", name).
		Limit(1).
		Scan(ctx)

	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Cluster version not found", zap.String("name", name))

		return nil, domain.ErrClusterVersionNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find cluster version by name", zap.String("name", name), zap.Error(err))

		return nil, err
	}

	return version, nil
}

func (r *clusterVersionRepo) List(ctx context.Context, onlyAvailable bool) ([]*domain.ClusterVersion, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing cluster versions", zap.Bool("only_available", onlyAvailable))

	var versions []*domain.ClusterVersion

	query := r.db.NewSelect().
		Model(&versions).
		OrderExpr("created_at DESC")

	if onlyAvailable {
		query.Where("available = ?", true)
	}

	err := query.Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list cluster versions", zap.Error(err))

		return nil, err
	}

	return versions, nil
}
