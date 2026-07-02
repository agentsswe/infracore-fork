package repository

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"time"

	"github.com/infradohq/infracore/internal/domain"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
)

type scalingPolicyRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

func NewScalingPolicyRepository(db *bun.DB, logger *zap.Logger) domain.ScalingPolicyRepository {
	return &scalingPolicyRepo{db: db, logger: logger}
}

func (r *scalingPolicyRepo) Create(ctx context.Context, policy *domain.ScalingPolicy) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	policy.CreatedAt = now
	policy.UpdatedAt = now

	r.logger.Debug("Creating scaling policy", zap.String("name", policy.Name))

	_, err := r.db.NewInsert().
		Model(policy).
		ExcludeColumn("uuid").
		Returning("uuid").
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to create scaling policy",
			zap.String("name", policy.Name),
			zap.Error(err))

		return err
	}

	r.logger.Info("Scaling policy created successfully",
		zap.String("name", policy.Name),
		zap.String("uuid", policy.UUID))

	return nil
}

func (r *scalingPolicyRepo) FindByUUID(ctx context.Context, uuid string) (*domain.ScalingPolicy, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	policy := new(domain.ScalingPolicy)

	r.logger.Debug("Finding scaling policy by UUID", zap.String("uuid", uuid))

	err := r.db.NewSelect().
		Model(policy).
		Where("uuid = ?", uuid).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Scaling policy not found", zap.String("uuid", uuid))

		return nil, domain.ErrScalingPolicyNotFound
	} else if err != nil {
		r.logger.Error("Failed to find scaling policy",
			zap.String("uuid", uuid),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Scaling policy found",
		zap.String("uuid", policy.UUID),
		zap.String("name", policy.Name))

	return policy, nil
}

func (r *scalingPolicyRepo) Update(ctx context.Context, policy *domain.ScalingPolicy) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	policy.UpdatedAt = time.Now()

	r.logger.Debug("Updating scaling policy",
		zap.String("uuid", policy.UUID),
		zap.String("name", policy.Name))

	_, err := r.db.NewUpdate().
		Model(policy).
		ExcludeColumn("uuid", "created_at").
		WherePK().
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update scaling policy",
			zap.String("uuid", policy.UUID),
			zap.String("name", policy.Name),
			zap.Error(err))

		return err
	}

	r.logger.Info("Scaling policy updated successfully",
		zap.String("uuid", policy.UUID),
		zap.String("name", policy.Name))

	return nil
}

func (r *scalingPolicyRepo) Delete(ctx context.Context, uuid string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Deleting scaling policy", zap.String("uuid", uuid))

	res, err := r.db.NewDelete().
		Model((*domain.ScalingPolicy)(nil)).
		Where("uuid = ?", uuid).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to delete scaling policy",
			zap.String("uuid", uuid),
			zap.Error(err))

		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		r.logger.Warn("Scaling policy not found", zap.String("uuid", uuid))

		return domain.ErrScalingPolicyNotFound
	}

	r.logger.Info("Scaling policy deleted successfully", zap.String("uuid", uuid))

	return nil
}

func (r *scalingPolicyRepo) ListByWorkspaceUUID(ctx context.Context, workspaceUUID string) ([]domain.ScalingPolicy, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing scaling policies for workspace", zap.String("workspace_uuid", workspaceUUID))

	var policies []domain.ScalingPolicy

	err := r.db.NewSelect().
		Model(&policies).
		Where("workspace_uuid = ?", workspaceUUID).
		OrderExpr("created_at DESC").
		Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list scaling policies by workspace UUID",
			zap.String("workspace_uuid", workspaceUUID),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Scaling policies listed successfully",
		zap.String("workspace_uuid", workspaceUUID),
		zap.Int("count", len(policies)))

	return policies, nil
}
