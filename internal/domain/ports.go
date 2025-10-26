package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// SeedClusterPortType identifies which consumer a port allocation is for.
type SeedClusterPortType string

const (
	// SeedClusterPortTypeAPI reserves a port for the Kubernetes API server.
	SeedClusterPortTypeAPI SeedClusterPortType = "api"
	// SeedClusterPortTypeKonnectivity reserves a port for the konnectivity proxy.
	SeedClusterPortTypeKonnectivity SeedClusterPortType = "konnectivity"
)

// SeedClusterPortAllocation tracks port usage for a seed/cluster pair.
type SeedClusterPortAllocation struct {
	bun.BaseModel `bun:"table:seed_cluster_port_allocations"`

	UUID            uuid.UUID           `bun:"uuid,pk,type:uuid,default:gen_random_uuid(),nullzero"`
	SeedClusterUUID uuid.UUID           `bun:"seed_cluster_uuid,type:uuid,notnull"`
	ClusterUUID     uuid.UUID           `bun:"cluster_uuid,type:uuid,notnull"`
	Port            int                 `bun:"port,notnull,type:int"`
	PortType        SeedClusterPortType `bun:"port_type,notnull,type:text"`
	AllocatedAt     time.Time           `bun:"allocated_at,notnull,default:now()"`
}

// SeedClusterPortRepository persists per-seed port allocations.
type SeedClusterPortRepository interface {
	AllocatePort(ctx context.Context, seedUUID, clusterUUID uuid.UUID, portType SeedClusterPortType, portStart, portEnd int) (int, error)
	ReleasePort(ctx context.Context, seedUUID, clusterUUID uuid.UUID, portType SeedClusterPortType) error
}
