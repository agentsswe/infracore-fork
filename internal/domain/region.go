package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Region struct {
	UUID      uuid.UUID `db:"uuid"`
	Name      string    `db:"name"       validate:"required,max=255"`
	Enabled   bool      `db:"enabled"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

type RegionRepository interface {
	Create(ctx context.Context, region *Region) error
	Delete(ctx context.Context, uuid uuid.UUID) error
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*Region, error)
	List(ctx context.Context, limit, offset int, enabled *bool) ([]*Region, error)
	Update(ctx context.Context, region *Region) error
}
