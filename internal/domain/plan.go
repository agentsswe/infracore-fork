package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// ClusterPlan represents a predefined resource footprint for customer clusters.
type ClusterPlan struct {
	bun.BaseModel `bun:"table:cluster_plans"`

	UUID        uuid.UUID `bun:"uuid,pk,type:uuid,default:gen_random_uuid(),nullzero"`
	Name        string    `bun:"name,notnull"                                         validate:"required,max=255"`
	Description string    `bun:"description"                                          validate:"max=1024"`
	CPU         uint64    `bun:"cpu,notnull,type:bigint"                              validate:"gte=0"`
	RAM         uint64    `bun:"ram,notnull,type:bigint"                              validate:"gte=0"`
	Storage     uint64    `bun:"storage,notnull,type:bigint"                          validate:"gte=0"`
	Replicas    int32     `bun:"replicas,notnull"                                     validate:"gte=0"`
	Price       float64   `bun:"price,notnull,type:numeric(10,2)"                     validate:"gte=0"`
	CreatedAt   time.Time `bun:"created_at,notnull,default:now()"`
	UpdatedAt   time.Time `bun:"updated_at,notnull,default:now()"`
}

// ResourceRequirements returns the CPU, RAM, and storage required by the cluster plan.
func (p *ClusterPlan) ResourceRequirements() (uint64, uint64, uint64) {
	if p == nil {
		return 0, 0, 0
	}

	return p.CPU, p.RAM, p.Storage
}

// ClusterPlanRepository defines the persistence contract for cluster plans.
type ClusterPlanRepository interface {
	FindByUUID(ctx context.Context, id uuid.UUID) (*ClusterPlan, error)
	List(ctx context.Context, limit, offset int) ([]*ClusterPlan, error)
}
