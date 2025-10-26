package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/infradohq/infracore/internal/service/workload"
	"go.uber.org/zap"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ClusterService orchestrates lifecycle operations for clusters, including
// placement decisions and seed resource accounting.
type ClusterService struct {
	clusterRepo        domain.ClusterRepository
	seedClusterRepo    domain.SeedClusterRepository
	clusterPlanRepo    domain.ClusterPlanRepository
	clusterVersionRepo domain.ClusterVersionRepository
	portAllocator      *SeedPortAllocator
	scorer             *PlacementScorer
	capiApplier        *CAPIApplierService
	workloadComposer   *workload.Composer
	logger             *zap.Logger
}

func NewClusterService(
	clusterRepo domain.ClusterRepository,
	seedClusterRepo domain.SeedClusterRepository,
	clusterPlanRepo domain.ClusterPlanRepository,
	clusterVersionRepo domain.ClusterVersionRepository,
	portAllocator *SeedPortAllocator,
	scorer *PlacementScorer,
	capiApplier *CAPIApplierService,
	workloadComposer *workload.Composer,
	logger *zap.Logger,
) *ClusterService {
	return &ClusterService{
		clusterRepo:        clusterRepo,
		seedClusterRepo:    seedClusterRepo,
		clusterPlanRepo:    clusterPlanRepo,
		clusterVersionRepo: clusterVersionRepo,
		portAllocator:      portAllocator,
		scorer:             scorer,
		capiApplier:        capiApplier,
		workloadComposer:   workloadComposer,
		logger:             logger,
	}
}

// CreateCluster persists a cluster and immediately places it on the best seed.
func (s *ClusterService) CreateCluster(ctx context.Context, cluster *domain.Cluster, regionUUID *uuid.UUID) (*domain.Cluster, error) {
	version, err := s.clusterVersionRepo.FindByUUID(ctx, cluster.ClusterVersionUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterVersionNotFound) {
			s.logger.Warn("Requested cluster version does not exist",
				zap.String("cluster_name", cluster.Name),
				zap.String("cluster_version_uuid", cluster.ClusterVersionUUID.String()))
		} else {
			s.logger.Error("Failed to resolve cluster version for cluster creation",
				zap.String("cluster_name", cluster.Name),
				zap.String("cluster_version_uuid", cluster.ClusterVersionUUID.String()),
				zap.Error(err))
		}

		return nil, err
	}

	if !version.Available {
		s.logger.Warn("Requested cluster version unavailable",
			zap.String("cluster_name", cluster.Name),
			zap.String("cluster_version_uuid", cluster.ClusterVersionUUID.String()))

		return nil, domain.ErrClusterVersionUnavailable
	}

	cluster.ClusterVersion = version

	clusterPlan, err := s.clusterPlanRepo.FindByUUID(ctx, cluster.PlanUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterPlanNotFound) {
			s.logger.Warn("Requested cluster plan does not exist",
				zap.String("cluster_name", cluster.Name),
				zap.String("plan_uuid", cluster.PlanUUID.String()))
		} else {
			s.logger.Error("Failed to resolve cluster plan for cluster creation",
				zap.String("cluster_name", cluster.Name),
				zap.String("plan_uuid", cluster.PlanUUID.String()),
				zap.Error(err))
		}

		return nil, err
	}

	cluster.Plan = clusterPlan

	bestScore, err := s.selectBestSeed(ctx, cluster, regionUUID)
	if err != nil {
		s.logger.Error("Failed to select seed for cluster creation",
			zap.String("cluster_name", cluster.Name),
			zap.String("plan_uuid", cluster.PlanUUID.String()),
			zap.Error(err))

		return nil, err
	}

	err = s.reserveSeedResources(ctx, bestScore.SeedCluster.UUID, cluster)
	if err != nil {
		s.logger.Error("Failed to reserve resources for cluster creation",
			zap.String("cluster_name", cluster.Name),
			zap.String("seed_uuid", bestScore.SeedCluster.UUID.String()),
			zap.String("plan_uuid", cluster.PlanUUID.String()),
			zap.Error(err))

		return nil, err
	}

	cluster.SeedClusterUUID = bestScore.SeedCluster.UUID

	err = s.clusterRepo.Create(ctx, cluster)
	if err != nil {
		s.logger.Error("Failed to create cluster",
			zap.String("cluster_name", cluster.Name),
			zap.Error(err))

		_ = s.releaseSeedResources(ctx, bestScore.SeedCluster.UUID, cluster)

		return nil, err
	}

	err = s.portAllocator.AllocatePorts(ctx, bestScore.SeedCluster, cluster)
	if err != nil {
		s.logger.Error("Failed to allocate ports for cluster",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("seed_uuid", bestScore.SeedCluster.UUID.String()),
			zap.Error(err))

		_ = s.releaseSeedResources(ctx, bestScore.SeedCluster.UUID, cluster)
		_ = s.clusterRepo.Delete(ctx, cluster.UUID)

		return nil, err
	}

	// Compose and apply workload CAPI resources for the new cluster.
	if s.capiApplier != nil && s.workloadComposer != nil {
		workloadObjects, composeErr := s.workloadComposer.Compose(ctx, cluster)
		if composeErr != nil {
			s.logger.Error("Failed to compose workload CAPI resources",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("cluster_name", cluster.Name),
				zap.Error(composeErr))
		} else if len(workloadObjects) > 0 {
			applyErr := s.capiApplier.ApplyCAPIResources(ctx, bestScore.SeedCluster.Slug, workloadObjects)
			if applyErr != nil {
				s.logger.Error("Failed to apply CAPI resources to seed cluster",
					zap.String("cluster_name", cluster.Name),
					zap.String("seed_slug", bestScore.SeedCluster.Slug),
					zap.Error(applyErr))
			} else {
				s.logger.Info("Successfully applied CAPI resources to seed cluster",
					zap.String("cluster_uuid", cluster.UUID.String()),
					zap.String("seed_slug", bestScore.SeedCluster.Slug),
					zap.Int("resource_count", len(workloadObjects)))
			}
		} else {
			s.logger.Info("No workload CAPI resources generated for cluster",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("cluster_name", cluster.Name))
		}
	} else {
		s.logger.Debug("CAPI workload composer not fully configured, skipping application",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name))
	}

	s.logger.Info("Cluster created and placed",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("cluster_version_uuid", cluster.ClusterVersionUUID.String()),
		zap.String("plan_uuid", cluster.PlanUUID.String()),
		zap.String("seed_uuid", cluster.SeedClusterUUID.String()),
		zap.Float64("placement_score", bestScore.Score))

	return cluster, nil
}

func (s *ClusterService) selectBestSeed(ctx context.Context, cluster *domain.Cluster, regionUUID *uuid.UUID) (*PlacementScore, error) {
	if cluster.Plan == nil {
		return nil, domain.ErrClusterPlanNotFound
	}

	seeds, err := s.seedClusterRepo.ListActive(ctx, regionUUID)
	if err != nil {
		return nil, err
	}

	if len(seeds) == 0 {
		return nil, domain.ErrNoActiveSeeds
	}

	scores := s.scorer.ScoreSeeds(cluster, seeds)

	bestScore, err := s.scorer.SelectBestSeed(scores)
	if err != nil {
		return nil, err
	}

	return bestScore, nil
}

func (s *ClusterService) reserveSeedResources(ctx context.Context, seedUUID uuid.UUID, cluster *domain.Cluster) error {
	if seedUUID == uuid.Nil {
		return domain.ErrSeedClusterNotFound
	}

	cpuReq, ramReq, _ := cluster.ResourceRequirements()
	if cpuReq == 0 && ramReq == 0 {
		return domain.ErrClusterPlanNotFound
	}

	return s.seedClusterRepo.IncrementAllocation(ctx, seedUUID, cpuReq, ramReq)
}

func (s *ClusterService) releaseSeedResources(ctx context.Context, seedUUID uuid.UUID, cluster *domain.Cluster) error {
	if seedUUID == uuid.Nil {
		return nil
	}

	var combinedErr error

	if cluster != nil {
		if err := s.portAllocator.ReleasePorts(ctx, seedUUID, cluster); err != nil {
			combinedErr = errors.Join(combinedErr, err)
		}

		cpuReq, ramReq, _ := cluster.ResourceRequirements()
		if cpuReq != 0 || ramReq != 0 {
			if err := s.seedClusterRepo.DecrementAllocation(ctx, seedUUID, cpuReq, ramReq); err != nil {
				combinedErr = errors.Join(combinedErr, err)
			}
		}
	}

	return combinedErr
}

// ApplyCAPIResourcesForCluster applies CAPI resources to the seed cluster for an existing cluster.
// This method can be used to apply or update CAPI resources after cluster creation.
func (s *ClusterService) ApplyCAPIResourcesForCluster(ctx context.Context, cluster *domain.Cluster, resources []client.Object) error {
	// Check if CAPI applier is configured
	if s.capiApplier == nil {
		s.logger.Warn("CAPI applier not configured, cannot apply resources",
			zap.String("cluster_uuid", cluster.UUID.String()))
		return domain.ErrCAPIApplierNotConfigured
	}

	// Validate that the cluster is placed on a seed
	if !cluster.IsPlaced() {
		return domain.ErrSeedClusterNotFound
	}

	// Get the seed cluster to retrieve its slug
	seed, err := s.seedClusterRepo.FindByUUID(ctx, cluster.SeedClusterUUID)
	if err != nil {
		s.logger.Error("Failed to find seed cluster for CAPI resource application",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("seed_uuid", cluster.SeedClusterUUID.String()),
			zap.Error(err))
		return err
	}

	// Validate resources before applying
	if err := s.capiApplier.ValidateResources(resources); err != nil {
		s.logger.Error("CAPI resources validation failed",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.Error(err))
		return err
	}

	// Apply CAPI resources
	err = s.capiApplier.ApplyCAPIResources(ctx, seed.Slug, resources)
	if err != nil {
		s.logger.Error("Failed to apply CAPI resources",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("seed_slug", seed.Slug),
			zap.Error(err))
		return err
	}

	s.logger.Info("Successfully applied CAPI resources for cluster",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("seed_slug", seed.Slug))

	return nil
}
