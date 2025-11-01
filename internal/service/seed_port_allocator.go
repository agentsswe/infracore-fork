package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

// allocatedPort tracks a port allocation for rollback purposes.
type allocatedPort struct {
	portType domain.SeedClusterPortType
	port     int
}

// SeedPortAllocator manages per-seed port assignments for workload clusters.
type SeedPortAllocator struct {
	portRepo    domain.SeedClusterPortRepository
	clusterRepo domain.ClusterRepository
	logger      *zap.Logger
}

func NewSeedPortAllocator(
	portRepo domain.SeedClusterPortRepository,
	clusterRepo domain.ClusterRepository,
	logger *zap.Logger,
) *SeedPortAllocator {
	return &SeedPortAllocator{
		portRepo:    portRepo,
		clusterRepo: clusterRepo,
		logger:      logger,
	}
}

func (a *SeedPortAllocator) AllocatePorts(ctx context.Context, seed *domain.SeedCluster, cluster *domain.Cluster) error {
	if seed == nil {
		return domain.ErrSeedClusterNotFound
	}

	if cluster == nil {
		return domain.ErrClusterNotFound
	}

	if cluster.UUID == uuid.Nil {
		return domain.ErrClusterNotFound
	}

	apiRangeStart, apiRangeEnd, err := seed.PortRange(domain.SeedClusterPortTypeAPI)
	if err != nil {
		return err
	}

	konnRangeStart, konnRangeEnd, err := seed.PortRange(domain.SeedClusterPortTypeKonnectivity)
	if err != nil {
		return err
	}

	apiPort, err := a.portRepo.AllocatePort(ctx, seed.UUID, cluster.UUID, domain.SeedClusterPortTypeAPI, apiRangeStart, apiRangeEnd)
	if err != nil {
		return err
	}

	var allocateErr error

	allocated := []allocatedPort{
		{domain.SeedClusterPortTypeAPI, apiPort},
	}

	konnPort, err := a.portRepo.AllocatePort(ctx, seed.UUID, cluster.UUID, domain.SeedClusterPortTypeKonnectivity, konnRangeStart, konnRangeEnd)
	if err != nil {
		a.logger.Error("Failed to allocate konnectivity port, rolling back API port",
			zap.String("seed_uuid", seed.UUID.String()),
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.Error(err))

		allocateErr = err
	} else {
		allocated = append(allocated, allocatedPort{domain.SeedClusterPortTypeKonnectivity, konnPort})
	}

	if allocateErr != nil {
		for _, alloc := range allocated {
			if alloc.port == 0 {
				continue
			}

			releaseErr := a.portRepo.ReleasePort(ctx, seed.UUID, cluster.UUID, alloc.portType)
			if releaseErr != nil {
				a.logger.Warn("Failed to release port after allocation error",
					zap.String("seed_uuid", seed.UUID.String()),
					zap.String("cluster_uuid", cluster.UUID.String()),
					zap.String("port_type", string(alloc.portType)),
					zap.Error(releaseErr))
			}
		}

		return allocateErr
	}

	cluster.APIPort = apiPort
	cluster.KonnectivityPort = konnPort

	a.logger.Info("Allocated cluster ports",
		zap.String("seed_uuid", seed.UUID.String()),
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.Int("api_port", apiPort),
		zap.Int("konnectivity_port", konnPort))

	return nil
}

func (a *SeedPortAllocator) ReleasePorts(ctx context.Context, seedUUID uuid.UUID, cluster *domain.Cluster) error {
	if seedUUID == uuid.Nil || cluster == nil {
		return nil
	}

	var combinedErr error

	for _, portInfo := range []struct {
		portType domain.SeedClusterPortType
	}{
		{domain.SeedClusterPortTypeAPI},
		{domain.SeedClusterPortTypeKonnectivity},
	} {
		err := a.portRepo.ReleasePort(ctx, seedUUID, cluster.UUID, portInfo.portType)
		if err != nil {
			a.logger.Warn("Failed to release seed port allocation",
				zap.String("seed_uuid", seedUUID.String()),
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("port_type", string(portInfo.portType)),
				zap.Error(err))
			combinedErr = errors.Join(combinedErr, err)
		}
	}

	cluster.APIPort = 0
	cluster.KonnectivityPort = 0

	return combinedErr
}
