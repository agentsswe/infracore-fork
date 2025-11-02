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

type clusterPlanRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

// NewClusterPlanRepository returns a Bun-backed implementation of ClusterPlanRepository.
func NewClusterPlanRepository(db *bun.DB, logger *zap.Logger) domain.ClusterPlanRepository {
	return &clusterPlanRepo{
		db:     db,
		logger: logger,
	}
}

func (r *clusterPlanRepo) FindByUUID(ctx context.Context, id uuid.UUID) (*domain.ClusterPlan, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	plan := new(domain.ClusterPlan)

	r.logger.Debug("Finding cluster plan by UUID", zap.String("uuid", id.String()))

	err := r.db.NewSelect().
		Model(plan).
		Where("uuid = ?", id).
		Limit(1).
		Scan(ctx)

	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Cluster plan not found", zap.String("uuid", id.String()))

		return nil, domain.ErrClusterPlanNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find cluster plan by UUID", zap.String("uuid", id.String()), zap.Error(err))

		return nil, err
	}

	r.logger.Info("Cluster plan found", zap.String("uuid", id.String()))

	return plan, nil
}

func (r *clusterPlanRepo) List(ctx context.Context, limit, offset int) ([]*domain.ClusterPlan, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing cluster plans", zap.Int("limit", limit), zap.Int("offset", offset))

	var plans []*domain.ClusterPlan

	err := r.db.NewSelect().
		Model(&plans).
		OrderExpr("created_at DESC").
		Limit(limit).
		Offset(offset).
		Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list cluster plans", zap.Error(err))

		return nil, err
	}

	r.logger.Info("Cluster plans listed successfully", zap.Int("count", len(plans)))

	return plans, nil
}
