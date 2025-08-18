package repository

import (
	"context"
	"errors"
	"time"

	"github.com/infradohq/infracore/internal/domain"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

type userRepo struct {
	db     *pgx.Conn
	logger *zap.Logger
}

func NewUserRepository(db *pgx.Conn, logger *zap.Logger) domain.UserRepository {
	return &userRepo{db: db, logger: logger}
}

func NewDB(ctx context.Context, dsn string) (*pgx.Conn, error) {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func (r *userRepo) Create(ctx context.Context, user *domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now()
	user.CreatedAt = now
	user.UpdatedAt = now

	query := `INSERT INTO users (username, email, password, first_name, last_name, created_at, updated_at) 
              VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`
	r.logger.Debug("Executing create user query",
		zap.String("username", user.Username),
		zap.String("email", user.Email))
	err := r.db.QueryRow(ctx, query,
		user.Username, user.Email, user.Password, user.FirstName, user.LastName,
		user.CreatedAt, user.UpdatedAt).Scan(&user.ID)
	if err != nil {
		r.logger.Error("Failed to create user",
			zap.String("username", user.Username),
			zap.Error(err))
		return err
	}
	r.logger.Info("User created successfully",
		zap.String("username", user.Username),
		zap.Int64("user_id", user.ID))
	return nil
}

func (r *userRepo) FindByUsername(ctx context.Context, username string) (*domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	user := &domain.User{}
	query := `SELECT id, username, email, password, first_name, last_name, created_at, updated_at 
              FROM users WHERE username = $1 LIMIT 1`
	r.logger.Debug("Executing find user by username query", zap.String("username", username))
	err := r.db.QueryRow(ctx, query, username).Scan(
		&user.ID, &user.Username, &user.Email, &user.Password,
		&user.FirstName, &user.LastName, &user.CreatedAt, &user.UpdatedAt)
	if err == pgx.ErrNoRows {
		r.logger.Warn("User not found", zap.String("username", username))
		return nil, errors.New("user not found")
	}
	if err != nil {
		r.logger.Error("Failed to find user",
			zap.String("username", username),
			zap.Error(err))
		return nil, err
	}
	r.logger.Info("User found",
		zap.String("username", username),
		zap.Int64("user_id", user.ID))
	return user, nil
}

func (r *userRepo) CreateRefreshToken(ctx context.Context, token *domain.RefreshToken) error {
	// TODO: I need a cleanup to drop these refresh tokens from database that has already been expired

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	query := `INSERT INTO refresh_tokens (token, user_id, expires_at, created_at) 
              VALUES ($1, $2, $3, $4)`
	r.logger.Debug("Executing create refresh token query",
		zap.String("token", token.Token),
		zap.Int64("user_id", token.UserID))
	_, err := r.db.Exec(ctx, query, token.Token, token.UserID, token.ExpiresAt, token.CreatedAt)
	if err != nil {
		r.logger.Error("Failed to create refresh token",
			zap.String("token", token.Token),
			zap.Int64("user_id", token.UserID),
			zap.Error(err))
		return err
	}
	r.logger.Info("Refresh token created successfully",
		zap.String("token", token.Token),
		zap.Int64("user_id", token.UserID))
	return nil
}

func (r *userRepo) FindRefreshToken(ctx context.Context, token string) (*domain.RefreshToken, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	refreshToken := &domain.RefreshToken{}
	query := `SELECT token, user_id, expires_at, created_at 
              FROM refresh_tokens WHERE token = $1 LIMIT 1`
	r.logger.Debug("Executing find refresh token query", zap.String("token", token))
	err := r.db.QueryRow(ctx, query, token).Scan(
		&refreshToken.Token, &refreshToken.UserID, &refreshToken.ExpiresAt, &refreshToken.CreatedAt)
	if err == pgx.ErrNoRows {
		r.logger.Warn("Refresh token not found", zap.String("token", token))
		return nil, errors.New("refresh token not found")
	}
	if err != nil {
		r.logger.Error("Failed to find refresh token",
			zap.String("token", token),
			zap.Error(err))
		return nil, err
	}
	r.logger.Info("Refresh token found",
		zap.String("token", token),
		zap.Int64("user_id", refreshToken.UserID))
	return refreshToken, nil
}
