package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type SeedCluster struct {
	bun.BaseModel `bun:"table:seed_clusters"`

	UUID                  uuid.UUID  `bun:"uuid,pk,type:uuid,default:gen_random_uuid(),nullzero"`
	Slug                  string     `bun:"slug,notnull,unique"`
	RegionUUID            uuid.UUID  `bun:"region_uuid,type:uuid,notnull"                          validate:"required"`
	Region                *Region    `bun:"rel:belongs-to,join:region_uuid=uuid"`
	Enabled               bool       `bun:"enabled,notnull,default:false"`
	CPUCapacity           uint64     `bun:"cpu_capacity,notnull,type:bigint"                       validate:"required"`
	RAMCapacity           uint64     `bun:"ram_capacity,notnull,type:bigint"                       validate:"required"`
	APIPortStart          int        `bun:"api_port_start,notnull,type:int,default:30000"          validate:"required,gte=1,lte=65535"`
	APIPortEnd            int        `bun:"api_port_end,notnull,type:int,default:30999"            validate:"required,gte=1,lte=65535"`
	KonnectivityPortStart int        `bun:"konnectivity_port_start,notnull,type:int,default:31000" validate:"required,gte=1,lte=65535"`
	KonnectivityPortEnd   int        `bun:"konnectivity_port_end,notnull,type:int,default:31999"   validate:"required,gte=1,lte=65535"`
	CPUAllocated          uint64     `bun:"cpu_allocated,notnull,type:bigint,default:0"`
	RAMAllocated          uint64     `bun:"ram_allocated,notnull,type:bigint,default:0"`
	CreatedAt             time.Time  `bun:"created_at,notnull,default:now()"`
	UpdatedAt             time.Time  `bun:"updated_at,notnull,default:now()"`
	Clusters              []*Cluster `bun:"rel:has-many,join:uuid=seed_cluster_uuid"`
}

// AvailableResources returns the available resources on the seed.
func (s *SeedCluster) AvailableResources() (uint64, uint64) {
	availCPU := s.CPUCapacity - s.CPUAllocated
	availRAM := s.RAMCapacity - s.RAMAllocated

	return availCPU, availRAM
}

// UtilizationPercent returns resource utilization as percentage.
func (s *SeedCluster) UtilizationPercent() (float64, float64) {
	var cpuUtil, ramUtil float64

	if s.CPUCapacity > 0 {
		cpuUtil = float64(s.CPUAllocated) / float64(s.CPUCapacity) * 100
	}

	if s.RAMCapacity > 0 {
		ramUtil = float64(s.RAMAllocated) / float64(s.RAMCapacity) * 100
	}

	return cpuUtil, ramUtil
}

// CanFit checks if the seed can accommodate the requested resources.
func (s *SeedCluster) CanFit(cpuReq, ramReq uint64) bool {
	availCPU, availRAM := s.AvailableResources()

	return availCPU >= cpuReq && availRAM >= ramReq
}

// PortRange returns the inclusive port range for the provided port type.
func (s *SeedCluster) PortRange(portType SeedClusterPortType) (int, int, error) {
	var start, end int

	switch portType {
	case SeedClusterPortTypeAPI:
		start, end = s.APIPortStart, s.APIPortEnd
	case SeedClusterPortTypeKonnectivity:
		start, end = s.KonnectivityPortStart, s.KonnectivityPortEnd
	default:
		return 0, 0, ErrUnknownPortType
	}

	if start <= 0 || end <= 0 || start > end {
		return 0, 0, ErrInvalidPortRange
	}

	return start, end, nil
}

type SeedClusterRepository interface {
	Create(ctx context.Context, seedCluster *SeedCluster) error
	Delete(ctx context.Context, uuid uuid.UUID) error
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*SeedCluster, error)
	FindBySlug(ctx context.Context, slug string) (*SeedCluster, error)
	List(ctx context.Context, limit, offset int, regionUUID *uuid.UUID) ([]*SeedCluster, error)
	ListActive(ctx context.Context, regionUUID *uuid.UUID) ([]*SeedCluster, error)
	Update(ctx context.Context, seedCluster *SeedCluster) error
	UpdateResources(ctx context.Context, uuid uuid.UUID, cpuAlloc, ramAlloc uint64) error
	IncrementAllocation(ctx context.Context, uuid uuid.UUID, cpuDelta, ramDelta uint64) error
	DecrementAllocation(ctx context.Context, uuid uuid.UUID, cpuDelta, ramDelta uint64) error
}
