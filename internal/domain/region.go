package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type Region struct {
	bun.BaseModel `bun:"table:regions"`

	UUID       uuid.UUID `bun:"uuid,pk,type:uuid,default:gen_random_uuid(),nullzero"`
	Slug       string    `bun:"slug,notnull,unique"                                  validate:"required,max=255"`
	Name       string    `bun:"name,notnull,unique"                                  validate:"required,max=255"`
	Location   string    `bun:"location,notnull"                                     validate:"required,max=255"`
	RegionArea string    `bun:"region_area,notnull"                                  validate:"required,max=255"`
	Enabled    bool      `bun:"enabled,notnull,default:false"`
	CreatedAt  time.Time `bun:"created_at,notnull,default:now()"`
	UpdatedAt  time.Time `bun:"updated_at,notnull,default:now()"`
}

type RegionRepository interface {
	Create(ctx context.Context, region *Region) error
	Delete(ctx context.Context, uuid uuid.UUID) error
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*Region, error)
	FindBySlug(ctx context.Context, slug string) (*Region, error)
	List(ctx context.Context, limit, offset int, enabled *bool) ([]*Region, error)
	Update(ctx context.Context, region *Region) error
}
