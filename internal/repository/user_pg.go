package repository

import (
	"context"
	"errors"
	"time"

	"github.com/infradohq/infracore/internal/domain"
	"github.com/jackc/pgx/v5"
)

type userRepo struct {
	db *pgx.Conn
}

func NewUserRepository(db *pgx.Conn) domain.UserRepository {
	return &userRepo{db: db}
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
	return r.db.QueryRow(ctx, query,
		user.Username, user.Email, user.Password, user.FirstName, user.LastName,
		user.CreatedAt, user.UpdatedAt).Scan(&user.ID)
}

func (r *userRepo) FindByUsername(ctx context.Context, username string) (*domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	user := &domain.User{}
	query := `SELECT id, username, email, password, first_name, last_name, created_at, updated_at 
              FROM users WHERE username = $1 LIMIT 1`
	err := r.db.QueryRow(ctx, query, username).Scan(
		&user.ID, &user.Username, &user.Email, &user.Password,
		&user.FirstName, &user.LastName, &user.CreatedAt, &user.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, errors.New("user not found")
	}
	return user, err
}
