package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type SeedCluster struct {
	UUID             uuid.UUID `db:"uuid"`
	Slug             string    `db:"slug"              validate:"required,max=255"`
	RegionUUID       uuid.UUID `db:"region_uuid"       validate:"required"`
	Endpoint         string    `db:"endpoint"          validate:"required,max=255"`
	CPUCapacity      int64     `db:"cpu_capacity"      validate:"required,min=0"`
	RAMCapacity      int64     `db:"ram_capacity"      validate:"required,min=0"`
	StorageCapacity  int64     `db:"storage_capacity"  validate:"required,min=0"`
	CPUAllocated     int64     `db:"cpu_allocated"     validate:"min=0"`
	RAMAllocated     int64     `db:"ram_allocated"     validate:"min=0"`
	StorageAllocated int64     `db:"storage_allocated" validate:"min=0"`
	CreatedAt        time.Time `db:"created_at"`
	UpdatedAt        time.Time `db:"updated_at"`
}

type SeedClusterRepository interface {
	Create(ctx context.Context, seedCluster *SeedCluster) error
	Delete(ctx context.Context, uuid uuid.UUID) error
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*SeedCluster, error)
	FindBySlug(ctx context.Context, slug string) (*SeedCluster, error)
	List(ctx context.Context, limit, offset int, regionUUID *uuid.UUID) ([]*SeedCluster, error)
	Update(ctx context.Context, seedCluster *SeedCluster) error
}
