package domain

import (
	"context"
	"time"
)

type User struct {
	ID        int64     `db:"id"`
	Username  string    `db:"username" validate:"required,alphanum,max=50"`
	Email     string    `db:"email" validate:"required,email,max=255"`
	Password  string    `db:"password" validate:"required,min=8"`
	FirstName string    `db:"first_name" validate:"required,max=50"`
	LastName  string    `db:"last_name" validate:"required,max=50"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

type RefreshToken struct {
	Token     string    `db:"token"`
	UserID    int64     `db:"user_id"`
	ExpiresAt time.Time `db:"expires_at"`
	CreatedAt time.Time `db:"created_at"`
}

type UserRepository interface {
	Create(ctx context.Context, user *User) error
	FindByUsername(ctx context.Context, username string) (*User, error)
	CreateRefreshToken(ctx context.Context, token *RefreshToken) error
	FindRefreshToken(ctx context.Context, token string) (*RefreshToken, error)
}
