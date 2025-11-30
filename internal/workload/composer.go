package workload

import (
	"errors"

	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/domain"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Composer renders workload control plane objects for a cluster.
type Composer struct {
	config        *config.Config
	runtimeClient kubernetes.Interface
}

var (
	errClusterNil              = errors.New("cluster cannot be nil")
	errSeedClusterNil          = errors.New("seed cluster cannot be nil")
	errSeedClusterRegionNil    = errors.New("seed cluster region must be loaded")
	errClusterVersionMissing   = errors.New("cluster version must be loaded before composing workload resources")
	errClusterPlanMissing      = errors.New("cluster plan must be loaded before composing workload resources")
	errClusterPortsUnallocated = errors.New("cluster ports must be allocated before composing workload resources")
)

// NewComposer returns a Composer with the provided configuration.
// runtimeClient is the Kubernetes client for the runtime cluster (where infracore runs).
func NewComposer(cfg *config.Config, runtimeClient kubernetes.Interface) (*Composer, error) {
	composer := &Composer{
		config:        cfg,
		runtimeClient: runtimeClient,
	}

	return composer, nil
}

// Compose generates the list of client objects that should be applied for the workload cluster.
// The seedCluster must have its Region relation loaded.
func (c *Composer) Compose(cluster *domain.Cluster, seedCluster *domain.SeedCluster) ([]client.Object, error) {
	if cluster == nil {
		return nil, errClusterNil
	}

	if seedCluster == nil {
		return nil, errSeedClusterNil
	}

	if seedCluster.Region == nil {
		return nil, errSeedClusterRegionNil
	}

	if cluster.ClusterVersion == nil {
		return nil, errClusterVersionMissing
	}

	if cluster.Plan == nil {
		return nil, errClusterPlanMissing
	}

	const maxPort = 65535
	if cluster.APIPort < 1 || cluster.APIPort > maxPort || cluster.KonnectivityPort < 1 || cluster.KonnectivityPort > maxPort {
		return nil, errClusterPortsUnallocated
	}

	// Build aggregator with runtime client for headscale component
	aggregator := NewAggregatingComposer(
		newNamespaceComponent(),
		newHeadscaleComponent(c.config, c.runtimeClient),
		newClusterComponent(c.config),
		newIngressTCPComponent(c.config),
	)

	return aggregator.Compose(cluster, seedCluster)
}
