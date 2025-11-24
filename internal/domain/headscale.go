package domain

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

var (
	errClusterRequired              = errors.New("cluster required")
	errRegionRequired               = errors.New("region required")
	errSeedClusterRequired          = errors.New("seed cluster reference missing")
	errHeadscaleDomainTemplateEmpty = errors.New("headscale domain template not configured")
)

// GetHeadscaleHost generates the Headscale host (without protocol) for a given cluster.
// The namespace is derived from the cluster UUID (lowercased).
func GetHeadscaleHost(clusterUUID uuid.UUID, seedClusterSlug, regionSlug, domainTemplate string) string {
	namespace := GetClusterNamespace(clusterUUID)
	hostSuffix := fmt.Sprintf(domainTemplate, seedClusterSlug, regionSlug)

	return fmt.Sprintf("%s.%s", namespace, hostSuffix)
}

// RenderHeadscaleURL generates the Headscale URL for a given cluster.
// Returns the full HTTPS URL for the Headscale instance.
func RenderHeadscaleURL(cluster *Cluster, region *Region, domainTemplate string) (string, error) {
	if cluster == nil {
		return "", errClusterRequired
	}

	if region == nil {
		return "", errRegionRequired
	}

	if cluster.SeedCluster == nil {
		return "", errSeedClusterRequired
	}

	if domainTemplate == "" {
		return "", errHeadscaleDomainTemplateEmpty
	}

	host := GetHeadscaleHost(cluster.UUID, cluster.SeedCluster.Slug, region.Slug, domainTemplate)

	return "https://" + host, nil
}
