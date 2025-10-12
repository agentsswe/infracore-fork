package domain

import (
	"context"
	"time"
)

type User struct {
	UUID           string    `db:"uuid"`
	Email          string    `db:"email" validate:"required,email,max=255"`
	Password       string    `db:"password" validate:"required,min=8"`
	FirstName      string    `db:"first_name" validate:"required,max=50"`
	LastName       string    `db:"last_name" validate:"required,max=50"`
	WorkspaceUUIDs []string  `db:"workspace_uuids"`
	IsVerified     bool      `db:"is_verified"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

type Workspace struct {
	UUID        string    `db:"uuid"`
	Name        string    `db:"name" validate:"required,max=255"`
	Description string    `db:"description"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

type RefreshToken struct {
	Token     string    `db:"token"`
	UserUUID  string    `db:"user_uuid"`
	ExpiresAt time.Time `db:"expires_at"`
	CreatedAt time.Time `db:"created_at"`
}

type UserRepository interface {
	Create(ctx context.Context, user *User) error
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindByUUID(ctx context.Context, uuid string) (*User, error)
	AddWorkspace(ctx context.Context, userUUID, workspaceUUID string) error
	RemoveWorkspace(ctx context.Context, userUUID, workspaceUUID string) error
	CreateRefreshToken(ctx context.Context, token *RefreshToken) error
	FindRefreshToken(ctx context.Context, token string) (*RefreshToken, error)
}

type WorkspaceRepository interface {
	Create(ctx context.Context, workspace *Workspace) error
	FindByUUID(ctx context.Context, uuid string) (*Workspace, error)
	Update(ctx context.Context, workspace *Workspace) error
	Delete(ctx context.Context, uuid string) error
	List(ctx context.Context, limit, offset int) ([]*Workspace, error)
}
