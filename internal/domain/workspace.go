package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Workspace struct {
	UUID        uuid.UUID `db:"uuid"`
	Name        string    `db:"name"        validate:"required,max=255"`
	Description string    `db:"description"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

type WorkspaceRepository interface {
	Create(ctx context.Context, workspace *Workspace) error
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*Workspace, error)
	Update(ctx context.Context, workspace *Workspace) error
	Delete(ctx context.Context, uuid uuid.UUID) error
	List(ctx context.Context, limit, offset int) ([]*Workspace, error)
}
