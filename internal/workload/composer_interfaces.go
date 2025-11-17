package workload

import (
	"github.com/infradohq/infracore/internal/domain"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ComponentComposer is a small unit responsible for producing one or more Kubernetes objects
// for a workload cluster. Each component can focus on a single concern (namespace, control plane,
// headscale, ingress, etc.). Returning an empty slice is allowed.
type ComponentComposer interface {
	Compose(cluster *domain.Cluster, seedCluster *domain.SeedCluster) ([]client.Object, error)
}

// AggregatingComposer implements the same signature as the legacy monolithic Composer but
// delegates to a set of ComponentComposers. This enables incremental migration: existing code
// can depend on AggregatingComposer (or the old Composer) via the common method signature.
type AggregatingComposer struct {
	components []ComponentComposer
}

// NewAggregatingComposer builds an aggregator from a list of components. Order matters when
// there are implicit dependencies (e.g. namespace first, then objects inside it).
func NewAggregatingComposer(components ...ComponentComposer) *AggregatingComposer {
	return &AggregatingComposer{components: components}
}

// Compose calls each component in sequence, concatenating results. Errors short‑circuit so that
// partial sets of objects aren't returned silently.
func (a *AggregatingComposer) Compose(cluster *domain.Cluster, seedCluster *domain.SeedCluster) ([]client.Object, error) {
	var all []client.Object

	for _, c := range a.components {
		objs, err := c.Compose(cluster, seedCluster)
		if err != nil {
			return nil, err
		}

		if len(objs) > 0 {
			all = append(all, objs...)
		}
	}

	return all, nil
}

// NOTE: The existing monolithic Composer already matches the ComponentComposer signature, so it
// can be slotted into an AggregatingComposer alongside new granular composers without changes.
