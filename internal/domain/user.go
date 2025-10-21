package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type User struct {
	UUID           uuid.UUID   `db:"uuid"`
	Email          string      `db:"email"           validate:"required,email,max=255"`
	Password       string      `db:"password"        validate:"required,min=8"`
	FirstName      string      `db:"first_name"      validate:"required,max=50"`
	LastName       string      `db:"last_name"       validate:"required,max=50"`
	WorkspaceUUIDs []uuid.UUID `db:"workspace_uuids"`
	IsVerified     bool        `db:"is_verified"`
	CreatedAt      time.Time   `db:"created_at"`
	UpdatedAt      time.Time   `db:"updated_at"`
}

type RefreshToken struct {
	Token     string    `db:"token"`
	UserUUID  uuid.UUID `db:"user_uuid"`
	ExpiresAt time.Time `db:"expires_at"`
	CreatedAt time.Time `db:"created_at"`
}

type UserRepository interface {
	Create(ctx context.Context, user *User) error
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*User, error)
	AddWorkspace(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error
	RemoveWorkspace(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error
	CreateRefreshToken(ctx context.Context, token *RefreshToken) error
	FindRefreshToken(ctx context.Context, token string) (*RefreshToken, error)
}
