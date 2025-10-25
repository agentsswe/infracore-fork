package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
)

type planRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

// NewPlanRepository returns a Bun-backed implementation of PlanRepository.
func NewPlanRepository(db *bun.DB, logger *zap.Logger) domain.PlanRepository {
	return &planRepo{
		db:     db,
		logger: logger,
	}
}

func (r *planRepo) FindByUUID(ctx context.Context, id uuid.UUID) (*domain.Plan, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	plan := new(domain.Plan)

	r.logger.Debug("Finding plan by UUID", zap.String("uuid", id.String()))

	err := r.db.NewSelect().
		Model(plan).
		Where("uuid = ?", id).
		Limit(1).
		Scan(ctx)

	if errors.Is(err, sql.ErrNoRows) {
		r.logger.Warn("Plan not found", zap.String("uuid", id.String()))

		return nil, domain.ErrPlanNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find plan by UUID", zap.String("uuid", id.String()), zap.Error(err))

		return nil, err
	}

	r.logger.Info("Plan found", zap.String("uuid", id.String()))

	return plan, nil
}

func (r *planRepo) List(ctx context.Context, limit, offset int) ([]*domain.Plan, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing plans", zap.Int("limit", limit), zap.Int("offset", offset))

	var plans []*domain.Plan

	err := r.db.NewSelect().
		Model(&plans).
		OrderExpr("created_at DESC").
		Limit(limit).
		Offset(offset).
		Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list plans", zap.Error(err))

		return nil, err
	}

	r.logger.Info("Plans listed successfully", zap.Int("count", len(plans)))

	return plans, nil
}
