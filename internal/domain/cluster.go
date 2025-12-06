package domain

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

const (
	// HeadscaleUsername is the standard username used for all Headscale users across clusters.
	HeadscaleUsername = "root"
	// HeadscaleInstanceName is the standard name for Headscale instances in cluster namespaces.
	HeadscaleInstanceName = "headscale"
)

type Cluster struct {
	bun.BaseModel `bun:"table:clusters"`

	UUID               uuid.UUID       `bun:"uuid,pk,type:uuid,default:gen_random_uuid(),nullzero"`
	Name               string          `bun:"name,notnull"                                         validate:"required,max=253,min=1,lowercase,dns1123subdomain"`
	Description        string          `bun:"description,nullzero"                                 validate:"max=1024"`
	Tags               []string        `bun:"tags,array,nullzero"                                  validate:"max=50,dive,max=255"`
	SeedClusterUUID    uuid.UUID       `bun:"seed_cluster_uuid,type:uuid,notnull"                  validate:"required"`
	SeedCluster        *SeedCluster    `bun:"rel:belongs-to,join:seed_cluster_uuid=uuid"`
	WorkspaceUUID      uuid.UUID       `bun:"workspace_uuid,type:uuid,notnull"                     validate:"required"`
	Workspace          *Workspace      `bun:"rel:belongs-to,join:workspace_uuid=uuid"`
	ClusterVersionUUID uuid.UUID       `bun:"cluster_version_uuid,type:uuid,notnull"               validate:"required"`
	ClusterVersion     *ClusterVersion `bun:"rel:belongs-to,join:cluster_version_uuid=uuid"`
	PodCIDR            string          `bun:"pod_cidr,notnull,type:cidr"                           validate:"required"`
	ServiceCIDR        string          `bun:"service_cidr,notnull,type:cidr"                       validate:"required"`
	PlanUUID           uuid.UUID       `bun:"plan_uuid,type:uuid,notnull"                          validate:"required"`
	Plan               *ClusterPlan    `bun:"rel:belongs-to,join:plan_uuid=uuid"`
	APIPort            int             `bun:"api_port,notnull,type:int"`
	KonnectivityPort   int             `bun:"konnectivity_port,notnull,type:int"`
	ClusterReady       bool            `bun:"cluster_ready,notnull,default:false"`
	HeadscaleCreated   bool            `bun:"headscale_created,notnull,default:false"`
	CreatedAt          time.Time       `bun:"created_at,notnull,default:now()"`
	UpdatedAt          time.Time       `bun:"updated_at,notnull,default:now()"`
	DeletedAt          *time.Time      `bun:"deleted_at,nullzero"`
}

// ResourceRequirements returns the resource requirements of the cluster.
func (c *Cluster) ResourceRequirements() (uint64, uint64, uint64) {
	if c.Plan == nil {
		return 0, 0, 0
	}

	return c.Plan.ResourceRequirements()
}

// IsPlaced returns true if the cluster has been placed on a seed.
func (c *Cluster) IsPlaced() bool {
	return c.SeedClusterUUID != uuid.Nil
}

// GetNamespace returns the namespace for a cluster's resources.
// The namespace is the cluster UUID lowercased.
func (c *Cluster) GetNamespace() string {
	return strings.ToLower(c.UUID.String())
}

// GetExternalAddress returns the external address for the cluster control plane.
// Returns empty string if seed cluster or region is not loaded.
// The domainTemplate should have two %s placeholders: first for seed slug, second for region slug.
// Example template: "cluster.%s.seed.%s.infrado.cloud".
func (c *Cluster) GetExternalAddress(domainTemplate string, seedCluster *SeedCluster) string {
	if seedCluster == nil || seedCluster.Region == nil {
		return ""
	}

	namespace := c.GetNamespace()
	domain := fmt.Sprintf(domainTemplate, seedCluster.Slug, seedCluster.Region.Slug)

	return fmt.Sprintf("%s.%s", namespace, domain)
}

// ClusterQueryOptions defines optional flags for cluster lookups.
type ClusterQueryOptions struct {
	IncludeDeleted        bool
	PreloadPlan           bool
	PreloadClusterVersion bool
	PreloadSeedCluster    bool
}

type ClusterRepository interface {
	Create(ctx context.Context, cluster *Cluster) error
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*Cluster, error)
	FindByWorkspaceUUID(ctx context.Context, workspaceUUID uuid.UUID, opts ClusterQueryOptions) ([]*Cluster, error)
	FindBySeedClusterUUID(ctx context.Context, seedClusterUUID uuid.UUID, includeDeleted bool) ([]*Cluster, error)
	FindWorkspaceUUID(ctx context.Context, clusterUUID uuid.UUID) (uuid.UUID, error)
	Update(ctx context.Context, cluster *Cluster) error
	UpdateStatus(ctx context.Context, cluster *Cluster) error
	Delete(ctx context.Context, uuid uuid.UUID) error
	List(ctx context.Context, limit, offset int, includeDeleted bool) ([]*Cluster, error)
}
