package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// ClusterVersion represents a Kubernetes version that can be assigned to clusters.
type ClusterVersion struct {
	bun.BaseModel `bun:"table:cluster_versions"`

	UUID      uuid.UUID `bun:"uuid,pk,type:uuid,default:gen_random_uuid(),nullzero"`
	Name      string    `bun:"name,notnull,unique"                                  validate:"required,max=255"`
	Available bool      `bun:"available,notnull,default:false"`
	CreatedAt time.Time `bun:"created_at,notnull,default:now()"`
	UpdatedAt time.Time `bun:"updated_at,notnull,default:now()"`
}

// ClusterVersionRepository defines persistence operations for cluster versions.
type ClusterVersionRepository interface {
	FindByUUID(ctx context.Context, id uuid.UUID) (*ClusterVersion, error)
	FindByName(ctx context.Context, name string) (*ClusterVersion, error)
	List(ctx context.Context, onlyAvailable bool) ([]*ClusterVersion, error)
}
