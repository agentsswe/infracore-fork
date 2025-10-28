package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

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

	allocated := []struct {
		portType domain.SeedClusterPortType
		port     int
	}{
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
		allocated = append(allocated, struct {
			portType domain.SeedClusterPortType
			port     int
		}{domain.SeedClusterPortTypeKonnectivity, konnPort})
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
	cluster.UpdatedAt = time.Now()

	err = a.clusterRepo.Update(ctx, cluster)
	if err != nil {
		a.logger.Error("Failed to persist allocated ports, releasing",
			zap.String("seed_uuid", seed.UUID.String()),
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.Error(err))

		for _, alloc := range allocated {
			releaseErr := a.portRepo.ReleasePort(ctx, seed.UUID, cluster.UUID, alloc.portType)
			if releaseErr != nil {
				a.logger.Warn("Failed to release port after cluster update failure",
					zap.String("seed_uuid", seed.UUID.String()),
					zap.String("cluster_uuid", cluster.UUID.String()),
					zap.String("port_type", string(alloc.portType)),
					zap.Error(releaseErr))
			}
		}

		return err
	}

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

	if cluster.APIPort != 0 || cluster.KonnectivityPort != 0 {
		cluster.APIPort = 0
		cluster.KonnectivityPort = 0
		cluster.UpdatedAt = time.Now()

		updateErr := a.clusterRepo.Update(ctx, cluster)
		if updateErr != nil {
			a.logger.Warn("Failed to reset cluster ports during release",
				zap.String("seed_uuid", seedUUID.String()),
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.Error(updateErr))
			combinedErr = errors.Join(combinedErr, updateErr)
		}
	}

	return combinedErr
}
