package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/infradohq/infracore/internal/workload"
	"github.com/infradohq/infracore/pkg/cidrcollision"
	cpv1 "github.com/k0sproject/k0smotron/api/controlplane/v1beta1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	errSeedClusterSlugRequired  = errors.New("seed cluster slug is required for namespace deletion")
	ErrKubeconfigSecretNotReady = errors.New("kubeconfig secret not ready")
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
	headscaleService   *HeadscaleService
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
	headscaleService *HeadscaleService,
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
		headscaleService:   headscaleService,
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

	// Validate and parse both CIDRs (parse once, validate ranges, check collision)
	podPrefix, err := s.cidrValidator.ValidateAndParse(cluster.PodCIDR)
	if err != nil {
		s.logger.Warn("Pod CIDR validation failed",
			zap.String("cluster_name", cluster.Name),
			zap.String("pod_cidr", cluster.PodCIDR),
			zap.Strings("allowed_cidrs", s.cidrValidator.AllowedCIDRs()),
			zap.Error(err))

		return nil, domain.ErrInvalidPodCIDR
	}

	servicePrefix, err := s.cidrValidator.ValidateAndParse(cluster.ServiceCIDR)
	if err != nil {
		s.logger.Warn("Service CIDR validation failed",
			zap.String("cluster_name", cluster.Name),
			zap.String("service_cidr", cluster.ServiceCIDR),
			zap.Strings("allowed_cidrs", s.cidrValidator.AllowedCIDRs()),
			zap.Error(err))

		return nil, domain.ErrInvalidServiceCIDR
	}

	// Check for collision between pod and service CIDRs
	err = cidrcollision.DetectOverlaps([]netip.Prefix{podPrefix, servicePrefix})
	if err != nil {
		s.logger.Warn("Pod and Service CIDR collision detected",
			zap.String("cluster_name", cluster.Name),
			zap.String("pod_cidr", cluster.PodCIDR),
			zap.String("service_cidr", cluster.ServiceCIDR),
			zap.Error(err))

		return nil, fmt.Errorf("%w: %w", domain.ErrCIDRsOverlap, err)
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
	workloadObjects, err := s.workloadComposer.Compose(cluster, bestScore.SeedCluster)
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

	s.logger.Info("Cluster created and placed",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("cluster_version_uuid", cluster.ClusterVersionUUID.String()),
		zap.String("plan_uuid", cluster.PlanUUID.String()),
		zap.String("seed_uuid", cluster.SeedClusterUUID.String()),
		zap.Float64("placement_score", bestScore.Score))

	return cluster, nil
}

// GetClusterReady retrieves the ready status of a cluster from its K0smotronControlPlane on the seed cluster.
// Returns true if the control plane is ready, false otherwise.
func (s *ClusterService) GetClusterReady(ctx context.Context, seedClusterSlug string, clusterNamespace string, clusterName string) (bool, error) {
	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return false, err
	}

	controlPlane := &cpv1.K0smotronControlPlane{}

	err = dynamicClient.Get(ctx, client.ObjectKey{Name: clusterName, Namespace: clusterNamespace}, controlPlane)
	if err != nil {
		if client.IgnoreNotFound(err) == nil {
			s.logger.Debug("K0smotronControlPlane not found on seed cluster",
				zap.String("seed_cluster_slug", seedClusterSlug),
				zap.String("cluster_name", clusterName),
				zap.String("namespace", clusterNamespace))

			return false, err
		}

		s.logger.Warn("Failed to get K0smotronControlPlane from seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.String("cluster_name", clusterName),
			zap.String("namespace", clusterNamespace),
			zap.Error(err))

		return false, err
	}

	return controlPlane.Status.Ready, nil
}

// DeleteCluster soft-deletes a cluster by setting its deleted_at timestamp and starts async operations
// to delete the cluster namespace from the seed cluster.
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

	s.logger.Info("Cluster marked for deletion",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("seed_uuid", cluster.SeedClusterUUID.String()))

	return nil
}

// GetKubeconfig retrieves the kubeconfig for a cluster from its seed cluster.
// The kubeconfig is stored in a Secret named <clustername>-kubeconfig in the cluster's namespace.
func (s *ClusterService) GetKubeconfig(ctx context.Context, cluster *domain.Cluster) ([]byte, error) {
	if cluster == nil {
		return nil, domain.ErrClusterNotFound
	}

	if cluster.SeedCluster == nil || cluster.SeedCluster.Slug == "" {
		return nil, errSeedClusterSlugRequired
	}

	clientset, err := s.k8sClientBuilder.BuildClientset(ctx, cluster.SeedCluster.Slug)
	if err != nil {
		s.logger.Error("Failed to build kubernetes clientset for seed cluster",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("seed_slug", cluster.SeedCluster.Slug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to build kubernetes clientset: %w", err)
	}

	namespace := cluster.GetNamespace()
	secretName := cluster.Name + "-kubeconfig"

	secret, err := clientset.CoreV1().Secrets(namespace).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.logger.Debug("Kubeconfig secret not found, cluster not ready yet",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("namespace", namespace),
				zap.String("secret_name", secretName))

			return nil, ErrKubeconfigSecretNotReady
		}

		s.logger.Error("Failed to get kubeconfig secret",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("namespace", namespace),
			zap.String("secret_name", secretName),
			zap.Error(err))

		return nil, fmt.Errorf("failed to get kubeconfig secret: %w", err)
	}

	kubeconfigData, ok := secret.Data["value"]
	if !ok || len(kubeconfigData) == 0 {
		s.logger.Warn("Kubeconfig secret missing 'value' key or empty",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("namespace", namespace),
			zap.String("secret_name", secretName))

		return nil, ErrKubeconfigSecretNotReady
	}

	s.logger.Info("Retrieved kubeconfig for cluster",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("namespace", namespace))

	return kubeconfigData, nil
}

// NodeInfo represents information about a Kubernetes node.
type NodeInfo struct {
	Name              string
	Status            string
	Roles             []string
	InternalIP        string
	ExternalIP        string
	KubeletVersion    string
	ContainerRuntime  string
	OperatingSystem   string
	Architecture      string
	CreatedAt         time.Time
	Ready             bool
	SchedulingEnabled bool
}

// ListNodes retrieves all nodes from the workload cluster.
// It uses the cluster's kubeconfig stored on the seed cluster to connect to the workload cluster's API.
func (s *ClusterService) ListNodes(ctx context.Context, cluster *domain.Cluster) ([]NodeInfo, error) {
	if cluster == nil {
		return nil, domain.ErrClusterNotFound
	}

	if cluster.SeedCluster == nil || cluster.SeedCluster.Slug == "" {
		return nil, errSeedClusterSlugRequired
	}

	namespace := cluster.GetNamespace()

	// Build a clientset for the workload cluster
	clientset, err := s.k8sClientBuilder.BuildWorkloadClusterClientset(
		ctx,
		cluster.SeedCluster.Slug,
		namespace,
		cluster.Name,
	)
	if err != nil {
		s.logger.Error("Failed to build workload cluster clientset",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("namespace", namespace),
			zap.Error(err))

		return nil, fmt.Errorf("failed to build workload cluster clientset: %w", err)
	}

	// List all nodes from the workload cluster
	nodeList, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		s.logger.Error("Failed to list nodes from workload cluster",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("namespace", namespace),
			zap.Error(err))

		return nil, fmt.Errorf("failed to list nodes from workload cluster: %w", err)
	}

	nodes := make([]NodeInfo, 0, len(nodeList.Items))
	for _, node := range nodeList.Items {
		nodeInfo := s.parseNodeInfo(&node)
		nodes = append(nodes, nodeInfo)
	}

	s.logger.Debug("Successfully listed nodes from workload cluster",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("namespace", namespace),
		zap.Int("count", len(nodes)))

	return nodes, nil
}

// parseNodeInfo extracts relevant information from a Kubernetes Node object.
func (s *ClusterService) parseNodeInfo(node *corev1.Node) NodeInfo {
	info := NodeInfo{
		Name:              node.Name,
		CreatedAt:         node.CreationTimestamp.Time,
		SchedulingEnabled: !node.Spec.Unschedulable,
	}

	// Extract roles from labels
	for label := range node.Labels {
		if role, found := strings.CutPrefix(label, "node-role.kubernetes.io/"); found {
			info.Roles = append(info.Roles, role)
		}
	}

	// Extract addresses
	for _, addr := range node.Status.Addresses {
		switch addr.Type { //nolint:exhaustive // only handling relevant address types
		case corev1.NodeInternalIP:
			info.InternalIP = addr.Address
		case corev1.NodeExternalIP:
			info.ExternalIP = addr.Address
		}
	}

	// Extract node info
	info.KubeletVersion = node.Status.NodeInfo.KubeletVersion
	info.ContainerRuntime = node.Status.NodeInfo.ContainerRuntimeVersion
	info.OperatingSystem = node.Status.NodeInfo.OperatingSystem
	info.Architecture = node.Status.NodeInfo.Architecture

	// Determine node readiness
	for _, condition := range node.Status.Conditions {
		if condition.Type == corev1.NodeReady {
			info.Ready = condition.Status == corev1.ConditionTrue
			if info.Ready {
				info.Status = "Ready"
			} else {
				info.Status = "NotReady"
			}

			break
		}
	}

	if info.Status == "" {
		info.Status = "Unknown"
	}

	return info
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
