package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/infradohq/infracore/internal/service/workload"
	"go.uber.org/zap"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1 "sigs.k8s.io/cluster-api/api/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	errSeedClusterSlugRequired = errors.New("seed cluster slug is required for namespace deletion")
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
	netmakerService    *NetmakerService
	cidrValidator      *CIDRValidator
	k8sClientBuilder   *K8sClientBuilder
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
	netmakerService *NetmakerService,
	cidrValidator *CIDRValidator,
	k8sClientBuilder *K8sClientBuilder,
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
		netmakerService:    netmakerService,
		cidrValidator:      cidrValidator,
		k8sClientBuilder:   k8sClientBuilder,
		logger:             logger,
	}
}

// CreateCluster persists a cluster and immediately places it on the best seed.
func (s *ClusterService) CreateCluster(ctx context.Context, cluster *domain.Cluster, regionUUID *uuid.UUID) (*domain.Cluster, error) {
	if cluster.UUID == uuid.Nil {
		cluster.UUID = uuid.New()
	}

	// Validate node CIDR is within allowed ranges
	err := s.cidrValidator.Validate(cluster.NodeCIDR)
	if err != nil {
		s.logger.Warn("Node CIDR validation failed",
			zap.String("cluster_name", cluster.Name),
			zap.String("node_cidr", cluster.NodeCIDR),
			zap.Strings("allowed_cidrs", s.cidrValidator.AllowedCIDRs()),
			zap.Error(err))

		return nil, domain.ErrInvalidNodeCIDR
	}

	// Resolve cluster version and plan in parallel
	version, plan, err := s.resolveClusterVersionAndPlan(ctx, cluster)
	if err != nil {
		return nil, err
	}

	cluster.ClusterVersion = version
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

	err = s.portAllocator.AllocatePorts(ctx, bestScore.SeedCluster, cluster)
	if err != nil {
		s.logger.Error("Failed to allocate ports for cluster prior to creation",
			zap.String("cluster_name", cluster.Name),
			zap.String("seed_uuid", bestScore.SeedCluster.UUID.String()),
			zap.Error(err))

		releaseErr := s.releaseSeedResources(ctx, bestScore.SeedCluster.UUID, cluster)
		if releaseErr != nil {
			s.logger.Warn("Failed to release seed resources after port allocation failure",
				zap.String("cluster_name", cluster.Name),
				zap.String("seed_uuid", bestScore.SeedCluster.UUID.String()),
				zap.Error(releaseErr))
		}

		return nil, err
	}

	// Compose and apply workload CAPI resources for the new cluster.
	workloadObjects, err := s.workloadComposer.Compose(cluster)
	if err != nil {
		s.logger.Error("Failed to compose workload CAPI resources",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.Error(err))

		releaseErr := s.releaseSeedResources(ctx, bestScore.SeedCluster.UUID, cluster)
		if releaseErr != nil {
			s.logger.Warn("Failed to release seed resources after workload composition failure",
				zap.String("cluster_name", cluster.Name),
				zap.String("seed_uuid", bestScore.SeedCluster.UUID.String()),
				zap.Error(releaseErr))
		}

		return nil, err
	}

	if len(workloadObjects) == 0 {
		s.logger.Info("No workload CAPI resources generated for cluster",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name))

		releaseErr := s.releaseSeedResources(ctx, bestScore.SeedCluster.UUID, cluster)
		if releaseErr != nil {
			s.logger.Warn("Failed to release seed resources after empty workload composition",
				zap.String("cluster_name", cluster.Name),
				zap.String("seed_uuid", bestScore.SeedCluster.UUID.String()),
				zap.Error(releaseErr))
		}

		return nil, domain.ErrNoWorkloadResources
	}

	err = s.clusterRepo.Create(ctx, cluster)
	if err != nil {
		s.logger.Error("Failed to create cluster",
			zap.String("cluster_name", cluster.Name),
			zap.Error(err))

		releaseErr := s.releaseSeedResources(ctx, bestScore.SeedCluster.UUID, cluster)
		if releaseErr != nil {
			s.logger.Warn("Failed to release seed resources after cluster creation failure",
				zap.String("cluster_name", cluster.Name),
				zap.String("seed_uuid", bestScore.SeedCluster.UUID.String()),
				zap.Error(releaseErr))
		}

		return nil, err
	}

	// Apply CAPI resources asynchronously
	// Use context.Background() because this goroutine must continue after the request completes
	capiCtx, cancel := context.WithTimeout(context.Background(), time.Minute)

	//nolint:contextcheck // intentional: goroutine outlives request context
	go func(ctx context.Context, cancel context.CancelFunc) {
		defer cancel()

		err := s.capiApplier.ApplyCAPIResources(ctx, bestScore.SeedCluster.Slug, workloadObjects)
		if err != nil {
			s.logger.Error("Failed to apply CAPI resources to seed cluster",
				zap.String("cluster_name", cluster.Name),
				zap.String("seed_slug", bestScore.SeedCluster.Slug),
				zap.Error(err))
		} else {
			s.logger.Info("Successfully applied CAPI resources to seed cluster",
				zap.String("cluster_name", cluster.Name),
				zap.String("seed_slug", bestScore.SeedCluster.Slug))
		}
	}(capiCtx, cancel)

	// Create Netmaker network asynchronously
	// Use context.Background() because this goroutine must continue after the request completes
	netmakerCtx, netmakerCancel := context.WithTimeout(context.Background(), 30*time.Second)

	//nolint:contextcheck // intentional: goroutine outlives request context
	go func(ctx context.Context, cancel context.CancelFunc) {
		defer cancel()

		err := s.netmakerService.CreateNetwork(ctx, cluster)
		if err != nil {
			s.logger.Error("Failed to create Netmaker network for cluster",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("cluster_name", cluster.Name),
				zap.Error(err))
		} else {
			s.logger.Info("Successfully created Netmaker network for cluster",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("cluster_name", cluster.Name))
		}
	}(netmakerCtx, netmakerCancel)

	s.logger.Info("Cluster created and placed",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("cluster_version_uuid", cluster.ClusterVersionUUID.String()),
		zap.String("plan_uuid", cluster.PlanUUID.String()),
		zap.String("seed_uuid", cluster.SeedClusterUUID.String()),
		zap.Float64("placement_score", bestScore.Score))

	return cluster, nil
}

// GetClusterPhase retrieves the current phase of a cluster from its CAPI Cluster CRD on the seed cluster.
// Returns the phase string or empty string if the cluster is not found or not yet created.
func (s *ClusterService) GetClusterPhase(ctx context.Context, seedClusterSlug string, clusterNamespace string, clusterName string) (string, error) {
	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", err
	}

	clusterCRD := &clusterv1.Cluster{}

	err = dynamicClient.Get(ctx, client.ObjectKey{Name: clusterName, Namespace: clusterNamespace}, clusterCRD)
	if err != nil {
		if client.IgnoreNotFound(err) != nil {
			s.logger.Warn("Cluster CRD not found on seed cluster",
				zap.String("seed_cluster_slug", seedClusterSlug),
				zap.String("cluster_name", clusterName),
				zap.String("namespace", clusterNamespace),
				zap.Error(err))
		}

		return "", err
	}

	return clusterCRD.Status.Phase, nil
}

// DeleteCluster soft-deletes a cluster by setting its deleted_at timestamp and starts async operations
// to delete the cluster namespace from the seed cluster and delete the Netmaker network.
func (s *ClusterService) DeleteCluster(ctx context.Context, cluster *domain.Cluster) error {
	if cluster == nil {
		return domain.ErrClusterNotFound
	}

	if cluster.UUID == uuid.Nil {
		return domain.ErrClusterNotFound
	}

	// Soft delete the cluster in the database
	err := s.clusterRepo.Delete(ctx, cluster.UUID)
	if err != nil {
		s.logger.Error("Failed to delete cluster from database",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.Error(err))

		return err
	}

	// Release seed resources
	releaseErr := s.releaseSeedResources(ctx, cluster.SeedClusterUUID, cluster)
	if releaseErr != nil {
		s.logger.Warn("Failed to release seed resources after cluster deletion",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("seed_uuid", cluster.SeedClusterUUID.String()),
			zap.Error(releaseErr))
	}

	// Delete namespace from seed cluster asynchronously
	if cluster.SeedClusterUUID != uuid.Nil && cluster.SeedCluster != nil {
		deleteCtx, cancel := context.WithTimeout(context.Background(), time.Minute)

		//nolint:contextcheck // intentional: goroutine outlives request context
		go func(ctx context.Context, cancel context.CancelFunc) {
			defer cancel()

			err := s.deleteClusterNamespace(ctx, cluster)
			if err != nil {
				s.logger.Error("Failed to delete cluster namespace from seed",
					zap.String("cluster_uuid", cluster.UUID.String()),
					zap.String("cluster_name", cluster.Name),
					zap.String("seed_slug", cluster.SeedCluster.Slug),
					zap.Error(err))
			} else {
				s.logger.Info("Successfully deleted cluster namespace from seed",
					zap.String("cluster_uuid", cluster.UUID.String()),
					zap.String("cluster_name", cluster.Name),
					zap.String("seed_slug", cluster.SeedCluster.Slug))
			}
		}(deleteCtx, cancel)
	}

	// Delete Netmaker network asynchronously
	netmakerCtx, netmakerCancel := context.WithTimeout(context.Background(), time.Minute)

	//nolint:contextcheck // intentional: goroutine outlives request context
	go func(ctx context.Context, cancel context.CancelFunc) {
		defer cancel()

		err := s.netmakerService.DeleteNetwork(ctx, cluster)
		if err != nil {
			s.logger.Error("Failed to delete Netmaker network for cluster",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("cluster_name", cluster.Name),
				zap.Error(err))
		} else {
			s.logger.Info("Successfully deleted Netmaker network for cluster",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("cluster_name", cluster.Name))
		}
	}(netmakerCtx, netmakerCancel)

	s.logger.Info("Cluster marked for deletion",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("seed_uuid", cluster.SeedClusterUUID.String()))

	return nil
}

// deleteClusterNamespace deletes the namespace for a cluster from the seed cluster, which will cascade delete
// all resources (CAPI Cluster, MachineDeployments, Machines, etc.) within that namespace.
func (s *ClusterService) deleteClusterNamespace(ctx context.Context, cluster *domain.Cluster) error {
	if cluster.SeedCluster == nil || cluster.SeedCluster.Slug == "" {
		return errSeedClusterSlugRequired
	}

	clientset, err := s.k8sClientBuilder.BuildClientset(ctx, cluster.SeedCluster.Slug)
	if err != nil {
		return fmt.Errorf("failed to build kubernetes clientset for seed cluster: %w", err)
	}

	// Delete the namespace - this cascades to delete all resources within it
	err = clientset.CoreV1().Namespaces().Delete(ctx, cluster.UUID.String(), metav1.DeleteOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.logger.Info("Cluster namespace already deleted or does not exist",
				zap.String("namespace", cluster.UUID.String()),
				zap.String("seed_slug", cluster.SeedCluster.Slug))

			return nil
		}

		return fmt.Errorf("failed to delete namespace %s from seed cluster: %w", cluster.UUID.String(), err)
	}

	return nil
}

// resolveClusterVersionAndPlan resolves both cluster version and plan, handling errors appropriately.
func (s *ClusterService) resolveClusterVersionAndPlan(ctx context.Context, cluster *domain.Cluster) (*domain.ClusterVersion, *domain.ClusterPlan, error) {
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

		return nil, nil, err
	}

	if !version.Available {
		s.logger.Warn("Requested cluster version unavailable",
			zap.String("cluster_name", cluster.Name),
			zap.String("cluster_version_uuid", cluster.ClusterVersionUUID.String()))

		return nil, nil, domain.ErrClusterVersionUnavailable
	}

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

		return nil, nil, err
	}

	return version, clusterPlan, nil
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
		releaseErr := s.portAllocator.ReleasePorts(ctx, seedUUID, cluster)
		if releaseErr != nil {
			combinedErr = errors.Join(combinedErr, releaseErr)
		}

		cpuReq, ramReq, _ := cluster.ResourceRequirements()
		if cpuReq != 0 || ramReq != 0 {
			decrementErr := s.seedClusterRepo.DecrementAllocation(ctx, seedUUID, cpuReq, ramReq)
			if decrementErr != nil {
				combinedErr = errors.Join(combinedErr, decrementErr)
			}
		}
	}

	return combinedErr
}
