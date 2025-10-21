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

type workspaceRepo struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewWorkspaceRepository(db *pgxpool.Pool, logger *zap.Logger) domain.WorkspaceRepository {
	return &workspaceRepo{db: db, logger: logger}
}

func (r *workspaceRepo) Create(ctx context.Context, workspace *domain.Workspace) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	workspace.CreatedAt = now
	workspace.UpdatedAt = now

	query := `INSERT INTO workspaces (name, description, created_at, updated_at)
              VALUES ($1, $2, $3, $4) RETURNING uuid`

	r.logger.Debug("Executing create workspace query",
		zap.String("name", workspace.Name))

	err := r.db.QueryRow(ctx, query,
		workspace.Name, workspace.Description,
		workspace.CreatedAt, workspace.UpdatedAt).Scan(&workspace.UUID)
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

func (r *workspaceRepo) FindByUUID(ctx context.Context, uuid uuid.UUID) (*domain.Workspace, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	workspace := &domain.Workspace{}
	query := `SELECT uuid, name, description, created_at, updated_at 
              FROM workspaces WHERE uuid = $1 LIMIT 1`

	r.logger.Debug("Executing find workspace by UUID query", zap.String("uuid", uuid.String()))

	err := r.db.QueryRow(ctx, query, uuid).Scan(
		&workspace.UUID, &workspace.Name, &workspace.Description,
		&workspace.CreatedAt, &workspace.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		r.logger.Warn("Workspace not found", zap.String("uuid", uuid.String()))

		return nil, domain.ErrWorkspaceNotFound
	} else if err != nil {
		r.logger.Error("Failed to find workspace",
			zap.String("uuid", uuid.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Workspace found",
		zap.String("uuid", uuid.String()),
		zap.String("name", workspace.Name))

	return workspace, nil
}

func (r *workspaceRepo) Update(ctx context.Context, workspace *domain.Workspace) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	workspace.UpdatedAt = time.Now()

	query := `UPDATE workspaces 
              SET name = $1, description = $2, updated_at = $3
              WHERE uuid = $4`

	r.logger.Debug("Executing update workspace query",
		zap.String("uuid", workspace.UUID.String()),
		zap.String("name", workspace.Name))

	_, err := r.db.Exec(ctx, query,
		workspace.Name, workspace.Description,
		workspace.UpdatedAt, workspace.UUID)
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

func (r *workspaceRepo) Delete(ctx context.Context, uuid uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	query := `DELETE FROM workspaces WHERE uuid = $1`

	r.logger.Debug("Executing delete workspace query", zap.String("uuid", uuid.String()))

	_, err := r.db.Exec(ctx, query, uuid)
	if err != nil {
		r.logger.Error("Failed to delete workspace",
			zap.String("uuid", uuid.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Workspace deleted successfully", zap.String("uuid", uuid.String()))

	return nil
}

func (r *workspaceRepo) List(ctx context.Context, limit, offset int) ([]*domain.Workspace, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	query := `SELECT uuid, name, description, created_at, updated_at 
              FROM workspaces 
              ORDER BY created_at DESC
              LIMIT $1 OFFSET $2`

	r.logger.Debug("Executing list workspaces query",
		zap.Int("limit", limit),
		zap.Int("offset", offset))

	rows, err := r.db.Query(ctx, query, limit, offset)
	if err != nil {
		r.logger.Error("Failed to list workspaces",
			zap.Int("limit", limit),
			zap.Int("offset", offset),
			zap.Error(err))

		return nil, err
	}
	defer rows.Close()

	var workspaces []*domain.Workspace
	for rows.Next() {
		workspace := &domain.Workspace{}

		err := rows.Scan(
			&workspace.UUID, &workspace.Name, &workspace.Description,
			&workspace.CreatedAt, &workspace.UpdatedAt)
		if err != nil {
			r.logger.Error("Failed to scan workspace row", zap.Error(err))

			return nil, err
		}

		workspaces = append(workspaces, workspace)
	}

	err = rows.Err()
	if err != nil {
		r.logger.Error("Error iterating workspace rows", zap.Error(err))

		return nil, err
	}

	r.logger.Info("Workspaces listed successfully",
		zap.Int("count", len(workspaces)),
		zap.Int("limit", limit),
		zap.Int("offset", offset))

	return workspaces, nil
}
