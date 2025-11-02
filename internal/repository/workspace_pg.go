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

type workspaceRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

func NewWorkspaceRepository(db *bun.DB, logger *zap.Logger) domain.WorkspaceRepository {
	return &workspaceRepo{db: db, logger: logger}
}

func (r *workspaceRepo) Create(ctx context.Context, workspace *domain.Workspace) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	workspace.CreatedAt = now
	workspace.UpdatedAt = now

	r.logger.Debug("Creating workspace", zap.String("name", workspace.Name))

	_, err := r.db.NewInsert().
		Model(workspace).
		ExcludeColumn("uuid").
		Returning("uuid").
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to create workspace",
			zap.String("name", workspace.Name),
			zap.Error(err))

		return err
	}

	r.logger.Info("Workspace created successfully",
		zap.String("name", workspace.Name),
		zap.String("workspace_uuid", workspace.UUID.String()))

	return nil
}

func (r *workspaceRepo) FindByUUID(ctx context.Context, workspaceUUID uuid.UUID) (*domain.Workspace, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	workspace := new(domain.Workspace)

	r.logger.Debug("Finding workspace by UUID", zap.String("uuid", workspaceUUID.String()))

	err := r.db.NewSelect().
		Model(workspace).
		Where("uuid = ?", workspaceUUID).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Workspace not found", zap.String("uuid", workspaceUUID.String()))

		return nil, domain.ErrWorkspaceNotFound
	} else if err != nil {
		r.logger.Error("Failed to find workspace",
			zap.String("uuid", workspaceUUID.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Workspace found",
		zap.String("uuid", workspace.UUID.String()),
		zap.String("name", workspace.Name))

	return workspace, nil
}

func (r *workspaceRepo) Update(ctx context.Context, workspace *domain.Workspace) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	workspace.UpdatedAt = time.Now()

	r.logger.Debug("Updating workspace",
		zap.String("uuid", workspace.UUID.String()),
		zap.String("name", workspace.Name))

	_, err := r.db.NewUpdate().
		Model(workspace).
		ExcludeColumn("uuid", "created_at").
		WherePK().
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update workspace",
			zap.String("uuid", workspace.UUID.String()),
			zap.String("name", workspace.Name),
			zap.Error(err))

		return err
	}

	r.logger.Info("Workspace updated successfully",
		zap.String("uuid", workspace.UUID.String()),
		zap.String("name", workspace.Name))

	return nil
}

func (r *workspaceRepo) Delete(ctx context.Context, workspaceUUID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Deleting workspace", zap.String("uuid", workspaceUUID.String()))

	res, err := r.db.NewDelete().
		Model((*domain.Workspace)(nil)).
		Where("uuid = ?", workspaceUUID).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to delete workspace",
			zap.String("uuid", workspaceUUID.String()),
			zap.Error(err))

		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		r.logger.Warn("Workspace not found", zap.String("uuid", workspaceUUID.String()))

		return domain.ErrWorkspaceNotFound
	}

	r.logger.Info("Workspace deleted successfully", zap.String("uuid", workspaceUUID.String()))

	return nil
}

func (r *workspaceRepo) List(ctx context.Context, limit, offset int) ([]*domain.Workspace, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing workspaces",
		zap.Int("limit", limit),
		zap.Int("offset", offset))

	var workspaces []*domain.Workspace

	err := r.db.NewSelect().
		Model(&workspaces).
		OrderExpr("created_at DESC").
		Limit(limit).
		Offset(offset).
		Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list workspaces",
			zap.Int("limit", limit),
			zap.Int("offset", offset),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Workspaces listed successfully",
		zap.Int("count", len(workspaces)))

	return workspaces, nil
}

func (r *workspaceRepo) ListByUserUUID(ctx context.Context, userUUID uuid.UUID) ([]*domain.Workspace, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing workspaces for user", zap.String("user_uuid", userUUID.String()))

	var workspaces []*domain.Workspace

	err := r.db.NewSelect().
		Model(&workspaces).
		Join("JOIN user_workspaces uw ON uw.workspace_uuid = workspace.uuid").
		Where("uw.user_uuid = ?", userUUID).
		OrderExpr("workspace.created_at DESC").
		Scan(ctx)
	if err != nil {
		r.logger.Error("Failed to list workspaces for user",
			zap.String("user_uuid", userUUID.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Workspaces listed for user",
		zap.String("user_uuid", userUUID.String()),
		zap.Int("count", len(workspaces)))

	return workspaces, nil
}
