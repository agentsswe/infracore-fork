package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type Workspace struct {
	bun.BaseModel `bun:"table:workspaces"`

	UUID        uuid.UUID `bun:"uuid,pk,type:uuid,default:gen_random_uuid(),nullzero"`
	Name        string    `bun:"name,notnull"                                         validate:"required,max=255"`
	Description string    `bun:"description"`
	CreatedAt   time.Time `bun:"created_at,notnull,default:now()"`
	UpdatedAt   time.Time `bun:"updated_at,notnull,default:now()"`
}

type WorkspaceRepository interface {
	Create(ctx context.Context, workspace *Workspace) error
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*Workspace, error)
	Update(ctx context.Context, workspace *Workspace) error
	Delete(ctx context.Context, uuid uuid.UUID) error
	List(ctx context.Context, limit, offset int) ([]*Workspace, error)
	ListByUserUUID(ctx context.Context, userUUID uuid.UUID) ([]*Workspace, error)
}
