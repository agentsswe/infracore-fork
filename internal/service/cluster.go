package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

// ClusterService orchestrates lifecycle operations for clusters, including
// placement decisions and seed resource accounting.
type ClusterService struct {
	clusterRepo        domain.ClusterRepository
	seedClusterRepo    domain.SeedClusterRepository
	planRepo           domain.PlanRepository
	clusterVersionRepo domain.ClusterVersionRepository
	scorer             *PlacementScorer
	logger             *zap.Logger
}

func NewClusterService(
	clusterRepo domain.ClusterRepository,
	seedClusterRepo domain.SeedClusterRepository,
	planRepo domain.PlanRepository,
	clusterVersionRepo domain.ClusterVersionRepository,
	scorer *PlacementScorer,
	logger *zap.Logger,
) *ClusterService {
	return &ClusterService{
		clusterRepo:        clusterRepo,
		seedClusterRepo:    seedClusterRepo,
		planRepo:           planRepo,
		clusterVersionRepo: clusterVersionRepo,
		scorer:             scorer,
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

	plan, err := s.planRepo.FindByUUID(ctx, cluster.PlanUUID)
	if err != nil {
		if errors.Is(err, domain.ErrPlanNotFound) {
			s.logger.Warn("Requested plan does not exist",
				zap.String("cluster_name", cluster.Name),
				zap.String("plan_uuid", cluster.PlanUUID.String()))
		} else {
			s.logger.Error("Failed to resolve plan for cluster creation",
				zap.String("cluster_name", cluster.Name),
				zap.String("plan_uuid", cluster.PlanUUID.String()),
				zap.Error(err))
		}

		return nil, err
	}

	cluster.Plan = plan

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
		return nil, domain.ErrPlanNotFound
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
		return domain.ErrPlanNotFound
	}

	return s.seedClusterRepo.IncrementAllocation(ctx, seedUUID, cpuReq, ramReq)
}

func (s *ClusterService) releaseSeedResources(ctx context.Context, seedUUID uuid.UUID, cluster *domain.Cluster) error {
	if seedUUID == uuid.Nil {
		return nil
	}

	cpuReq, ramReq, _ := cluster.ResourceRequirements()

	return s.seedClusterRepo.DecrementAllocation(ctx, seedUUID, cpuReq, ramReq)
}
