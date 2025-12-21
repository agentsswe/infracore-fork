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
	"github.com/uptrace/bun/driver/pgdriver"
	"go.uber.org/zap"
)

type userRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

func NewUserRepository(db *bun.DB, logger *zap.Logger) domain.UserRepository {
	return &userRepo{db: db, logger: logger}
}

func (r *userRepo) Create(ctx context.Context, user *domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	user.CreatedAt = now
	user.UpdatedAt = now
	user.IsVerified = true

	r.logger.Debug("Creating user", zap.String("email", user.Email))

	_, err := r.db.NewInsert().
		Model(user).
		ExcludeColumn("uuid").
		Returning("uuid").
		Exec(ctx)
	if err != nil {
		var pgErr pgdriver.Error
		if errors.As(err, &pgErr) && pgErr.Field('C') == "23505" {
			r.logger.Warn("User already exists",
				zap.String("email", user.Email))

			return domain.ErrUserAlreadyExists
		}

		r.logger.Error("Failed to create user",
			zap.String("email", user.Email),
			zap.Error(err))

		return err
	}

	r.logger.Info("User created successfully",
		zap.String("email", user.Email),
		zap.String("user_uuid", user.UUID.String()),
		zap.Bool("is_verified", user.IsVerified))

	return nil
}

func (r *userRepo) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	user := new(domain.User)

	r.logger.Debug("Finding user by email", zap.String("email", email))

	err := r.db.NewSelect().
		Model(user).
		Where("email = ?", email).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("User not found", zap.String("email", email))

		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find user by email",
			zap.String("email", email),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("User found",
		zap.String("email", email),
		zap.String("user_uuid", user.UUID.String()),
		zap.Bool("is_verified", user.IsVerified))

	return user, nil
}

func (r *userRepo) FindByUUID(ctx context.Context, userUUID uuid.UUID) (*domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	user := new(domain.User)

	r.logger.Debug("Finding user by UUID", zap.String("uuid", userUUID.String()))

	err := r.db.NewSelect().
		Model(user).
		Where("uuid = ?", userUUID).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("User not found", zap.String("uuid", userUUID.String()))

		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find user by UUID",
			zap.String("uuid", userUUID.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("User found",
		zap.String("email", user.Email),
		zap.String("user_uuid", user.UUID.String()),
		zap.Bool("is_verified", user.IsVerified))

	return user, nil
}

func (r *userRepo) AddWorkspace(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Adding workspace to user",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()))

	_, err := r.db.NewInsert().
		Model(&domain.UserWorkspace{
			UserUUID:      userUUID,
			WorkspaceUUID: workspaceUUID,
		}).
		On("CONFLICT (user_uuid, workspace_uuid) DO NOTHING").
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to add workspace to user",
			zap.String("user_uuid", userUUID.String()),
			zap.String("workspace_uuid", workspaceUUID.String()),
			zap.Error(err))

		return err
	}

	_, err = r.db.NewUpdate().
		Model((*domain.User)(nil)).
		Set("updated_at = ?", time.Now()).
		Where("uuid = ?", userUUID).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update user timestamp after workspace add",
			zap.String("user_uuid", userUUID.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Workspace added to user successfully",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()))

	return nil
}

func (r *userRepo) RemoveWorkspace(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Removing workspace from user",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()))

	res, err := r.db.NewDelete().
		Model((*domain.UserWorkspace)(nil)).
		Where("user_uuid = ?", userUUID).
		Where("workspace_uuid = ?", workspaceUUID).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to remove workspace from user",
			zap.String("user_uuid", userUUID.String()),
			zap.String("workspace_uuid", workspaceUUID.String()),
			zap.Error(err))

		return err
	}

	if count, _ := res.RowsAffected(); count == 0 {
		r.logger.Warn("Workspace not associated with user",
			zap.String("user_uuid", userUUID.String()),
			zap.String("workspace_uuid", workspaceUUID.String()))
	}

	_, err = r.db.NewUpdate().
		Model((*domain.User)(nil)).
		Set("updated_at = ?", time.Now()).
		Where("uuid = ?", userUUID).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to update user timestamp after workspace removal",
			zap.String("user_uuid", userUUID.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Workspace removed from user successfully",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()))

	return nil
}

func (r *userRepo) EnsureWorkspaceMembership(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Ensuring user workspace membership",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()))

	exists, err := r.db.NewSelect().
		Model((*domain.UserWorkspace)(nil)).
		Where("user_uuid = ?", userUUID).
		Where("workspace_uuid = ?", workspaceUUID).
		Exists(ctx)
	if err != nil {
		r.logger.Error("Failed to check user workspace membership",
			zap.String("user_uuid", userUUID.String()),
			zap.String("workspace_uuid", workspaceUUID.String()),
			zap.Error(err))

		return err
	}

	if !exists {
		r.logger.Warn("User does not belong to workspace",
			zap.String("user_uuid", userUUID.String()),
			zap.String("workspace_uuid", workspaceUUID.String()))

		return domain.ErrForbidden
	}

	return nil
}

func (r *userRepo) ListWorkspaceUUIDs(ctx context.Context, userUUID uuid.UUID) ([]uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Listing workspace memberships for user",
		zap.String("user_uuid", userUUID.String()))

	var workspaceUUIDs []uuid.UUID

	err := r.db.NewSelect().
		Model((*domain.UserWorkspace)(nil)).
		Column("workspace_uuid").
		Where("user_uuid = ?", userUUID).
		Scan(ctx, &workspaceUUIDs)
	if err != nil {
		r.logger.Error("Failed to query user workspace memberships",
			zap.String("user_uuid", userUUID.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Listed user workspace memberships",
		zap.String("user_uuid", userUUID.String()),
		zap.Int("count", len(workspaceUUIDs)))

	return workspaceUUIDs, nil
}

func (r *userRepo) CreateRefreshToken(ctx context.Context, token *domain.RefreshToken) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	r.logger.Debug("Creating refresh token",
		zap.String("token", token.Token),
		zap.String("user_uuid", token.UserUUID.String()))

	_, err := r.db.NewInsert().
		Model(token).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to create refresh token",
			zap.String("token", token.Token),
			zap.String("user_uuid", token.UserUUID.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Refresh token created successfully",
		zap.String("token", token.Token),
		zap.String("user_uuid", token.UserUUID.String()))

	return nil
}

func (r *userRepo) FindRefreshToken(ctx context.Context, token string) (*domain.RefreshToken, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	refreshToken := new(domain.RefreshToken)

	r.logger.Debug("Finding refresh token", zap.String("token", token))

	err := r.db.NewSelect().
		Model(refreshToken).
		Where("token = ?", token).
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
		r.logger.Warn("Refresh token not found", zap.String("token", token))

		return nil, domain.ErrRefreshTokenNotFound
	}

	if err != nil {
		r.logger.Error("Failed to find refresh token",
			zap.String("token", token),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("Refresh token found",
		zap.String("token", token),
		zap.String("user_uuid", refreshToken.UserUUID.String()))

	return refreshToken, nil
}
