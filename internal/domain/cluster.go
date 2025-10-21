package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Cluster struct {
	UUID            uuid.UUID  `db:"uuid"`
	Name            string     `db:"name"              validate:"required,max=255"`
	SeedClusterUUID uuid.UUID  `db:"seed_cluster_uuid" validate:"required"`
	WorkspaceUUID   uuid.UUID  `db:"workspace_uuid"    validate:"required"`
	Version         string     `db:"version"           validate:"required,max=50"`
	NodeCIDR        string     `db:"node_cidr"         validate:"required,cidr"`
	CreatedAt       time.Time  `db:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at"`
	DeletedAt       *time.Time `db:"deleted_at"`
}

type ClusterRepository interface {
	Create(ctx context.Context, cluster *Cluster) error
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*Cluster, error)
	FindByWorkspaceUUID(ctx context.Context, workspaceUUID uuid.UUID, includeDeleted bool) ([]*Cluster, error)
	FindBySeedClusterUUID(ctx context.Context, seedClusterUUID uuid.UUID, includeDeleted bool) ([]*Cluster, error)
	Update(ctx context.Context, cluster *Cluster) error
	Delete(ctx context.Context, uuid uuid.UUID) error
	List(ctx context.Context, limit, offset int, includeDeleted bool) ([]*Cluster, error)
}
