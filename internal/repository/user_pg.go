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

type userRepo struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewUserRepository(db *pgxpool.Pool, logger *zap.Logger) domain.UserRepository {
	return &userRepo{db: db, logger: logger}
}

func NewDB(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}

	return pool, nil
}

func (r *userRepo) Create(ctx context.Context, user *domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	user.CreatedAt = now
	user.UpdatedAt = now
	user.IsVerified = true // Set user as verified upon signup

	query := `INSERT INTO users (email, password, first_name, last_name, is_verified, created_at, updated_at) 
              VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING uuid`

	r.logger.Debug("Executing create user query",
		zap.String("email", user.Email))

	err := r.db.QueryRow(ctx, query,
		user.Email, user.Password, user.FirstName, user.LastName,
		user.IsVerified, user.CreatedAt, user.UpdatedAt).Scan(&user.UUID)
	if err != nil {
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

	user := &domain.User{}
	query := `SELECT uuid, email, password, first_name, last_name, workspace_uuids, is_verified, created_at, updated_at 
              FROM users WHERE email = $1 LIMIT 1`

	r.logger.Debug("Executing find user by email query", zap.String("email", email))

	err := r.db.QueryRow(ctx, query, email).Scan(
		&user.UUID, &user.Email, &user.Password,
		&user.FirstName, &user.LastName, &user.WorkspaceUUIDs, &user.IsVerified, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		r.logger.Warn("User not found", zap.String("email", email))

		return nil, domain.ErrUserNotFound
	} else if err != nil {
		r.logger.Error("Failed to find user",
			zap.String("email", email),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("User found",
		zap.String("email", email),
		zap.String("user_uuid", user.UUID.String()),
		zap.Bool("is_verified", user.IsVerified),
		zap.Int("workspace_count", len(user.WorkspaceUUIDs)))

	return user, nil
}

func (r *userRepo) FindByUUID(ctx context.Context, uuid uuid.UUID) (*domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	user := &domain.User{}
	query := `SELECT uuid, email, password, first_name, last_name, workspace_uuids, is_verified, created_at, updated_at 
              FROM users WHERE uuid = $1 LIMIT 1`

	r.logger.Debug("Executing find user by UUID query", zap.String("uuid", uuid.String()))

	err := r.db.QueryRow(ctx, query, uuid).Scan(
		&user.UUID, &user.Email, &user.Password,
		&user.FirstName, &user.LastName, &user.WorkspaceUUIDs, &user.IsVerified, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		r.logger.Warn("User not found", zap.String("uuid", uuid.String()))

		return nil, domain.ErrUserNotFound
	} else if err != nil {
		r.logger.Error("Failed to find user",
			zap.String("uuid", uuid.String()),
			zap.Error(err))

		return nil, err
	}

	r.logger.Info("User found",
		zap.String("user_uuid", user.UUID.String()),
		zap.String("email", user.Email),
		zap.Bool("is_verified", user.IsVerified),
		zap.Int("workspace_count", len(user.WorkspaceUUIDs)))

	return user, nil
}

func (r *userRepo) AddWorkspace(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	query := `UPDATE users 
              SET workspace_uuids = array_append(workspace_uuids, $1::uuid), 
                  updated_at = $2 
              WHERE uuid = $3 
              AND NOT ($1::uuid = ANY(workspace_uuids))`

	r.logger.Debug("Executing add workspace to user query",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()))

	_, err := r.db.Exec(ctx, query, workspaceUUID, time.Now(), userUUID)
	if err != nil {
		r.logger.Error("Failed to add workspace to user",
			zap.String("user_uuid", userUUID.String()),
			zap.String("workspace_uuid", workspaceUUID.String()),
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

	query := `UPDATE users 
              SET workspace_uuids = array_remove(workspace_uuids, $1::uuid), 
                  updated_at = $2 
              WHERE uuid = $3`

	r.logger.Debug("Executing remove workspace from user query",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()))

	_, err := r.db.Exec(ctx, query, workspaceUUID, time.Now(), userUUID)
	if err != nil {
		r.logger.Error("Failed to remove workspace from user",
			zap.String("user_uuid", userUUID.String()),
			zap.String("workspace_uuid", workspaceUUID.String()),
			zap.Error(err))

		return err
	}

	r.logger.Info("Workspace removed from user successfully",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()))

	return nil
}

func (r *userRepo) CreateRefreshToken(ctx context.Context, token *domain.RefreshToken) error {
	// TODO: I need a cleanup to drop these refresh tokens from database that has already been expired
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	query := `INSERT INTO refresh_tokens (token, user_uuid, expires_at, created_at) 
              VALUES ($1, $2, $3, $4)`

	r.logger.Debug("Executing create refresh token query",
		zap.String("token", token.Token),
		zap.String("user_uuid", token.UserUUID.String()))

	_, err := r.db.Exec(ctx, query, token.Token, token.UserUUID, token.ExpiresAt, token.CreatedAt)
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

	refreshToken := &domain.RefreshToken{}
	query := `SELECT token, user_uuid, expires_at, created_at 
              FROM refresh_tokens WHERE token = $1 LIMIT 1`

	r.logger.Debug("Executing find refresh token query", zap.String("token", token))

	err := r.db.QueryRow(ctx, query, token).Scan(
		&refreshToken.Token, &refreshToken.UserUUID, &refreshToken.ExpiresAt, &refreshToken.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		r.logger.Warn("Refresh token not found", zap.String("token", token))

		return nil, domain.ErrRefreshTokenNotFound
	} else if err != nil {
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
