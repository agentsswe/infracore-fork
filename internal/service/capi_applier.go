package service

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// CAPIApplierService applies CAPI CRDs to seed clusters.
// It retrieves kubeconfig from Secrets and uses it to connect to seed clusters.
type CAPIApplierService struct {
	k8sClientBuilder *K8sClientBuilder
	logger           *zap.Logger
}

const (
	fieldOwnerName = "infracore-cluster-controller"
)

var (
	errResourceNotClientObject = errors.New("resource does not implement client.Object")
	errResourceMissingGVK      = errors.New("resource missing GroupVersionKind")
	errResourceMissingName     = errors.New("resource missing metadata.name")
	errResourceIncompleteGVK   = errors.New("resource has incomplete GroupVersionKind")
	errResourcesNil            = errors.New("resources cannot be nil")
	errNoResources             = errors.New("no resources to apply")
)

// NewCAPIApplierService creates a new CAPIApplierService.
func NewCAPIApplierService(
	k8sClientBuilder *K8sClientBuilder,
	logger *zap.Logger,
) *CAPIApplierService {
	return &CAPIApplierService{
		k8sClientBuilder: k8sClientBuilder,
		logger:           logger,
	}
}

// ApplyCAPIResources applies the provided client objects to the target seed cluster.
func (s *CAPIApplierService) ApplyCAPIResources(ctx context.Context, seedClusterSlug string, resources []client.Object) error {
	s.logger.Info("Applying CAPI resources to seed cluster",
		zap.String("seed_cluster_slug", seedClusterSlug),
		zap.Int("resource_count", len(resources)))

	// Verify that the kubeconfig Secret exists before proceeding
	err := s.k8sClientBuilder.VerifySecretExists(ctx, seedClusterSlug)
	if err != nil {
		return fmt.Errorf("kubeconfig secret verification failed: %w", err)
	}

	// Build a dynamic client for the seed cluster
	seedClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		return fmt.Errorf("failed to build seed cluster client: %w", err)
	}

	// Apply each resource to the seed cluster
	for i, res := range resources {
		err := s.applyResource(ctx, seedClient, res, i)
		if err != nil {
			s.logger.Error("Failed to apply CAPI resource",
				zap.String("seed_cluster_slug", seedClusterSlug),
				zap.Int("resource_index", i),
				zap.Error(err))

			return fmt.Errorf("failed to apply resource %d: %w", i, err)
		}
	}

	s.logger.Info("Successfully applied all CAPI resources to seed cluster",
		zap.String("seed_cluster_slug", seedClusterSlug),
		zap.Int("resource_count", len(resources)))

	return nil
}

// ValidateResources validates that the CAPI resources are properly formatted.
// This is a helper method to check resources before attempting to apply them.
func (s *CAPIApplierService) ValidateResources(resources []client.Object) error {
	if resources == nil {
		return errResourcesNil
	}

	if len(resources) == 0 {
		return errNoResources
	}

	for i, res := range resources {
		gvk := res.GetObjectKind().GroupVersionKind()
		if gvk.Empty() {
			return fmt.Errorf("%w: index %d", errResourceMissingGVK, i)
		}

		if res.GetName() == "" {
			return fmt.Errorf("%w: index %d", errResourceMissingName, i)
		}

		// Group can be empty for core Kubernetes resources (e.g., Pods, Services)
		if gvk.Kind == "" || gvk.Version == "" {
			return fmt.Errorf("%w: index %d", errResourceIncompleteGVK, i)
		}
	}

	return nil
}

// applyResource applies a single resource to the seed cluster using Server-Side Apply.
func (s *CAPIApplierService) applyResource(ctx context.Context, seedClient client.Client, resource client.Object, index int) error {
	// Create a defensive copy so callers can reuse the same objects.
	copied, ok := resource.DeepCopyObject().(client.Object)
	if !ok {
		return fmt.Errorf("%w: %T", errResourceNotClientObject, resource)
	}

	gvk := copied.GetObjectKind().GroupVersionKind()
	kind := gvk.Kind
	name := copied.GetName()
	namespace := copied.GetNamespace()

	s.logger.Debug("Applying CAPI resource",
		zap.Int("index", index),
		zap.String("kind", kind),
		zap.String("name", name),
		zap.String("namespace", namespace))

	if gvk.Empty() {
		return fmt.Errorf("%w: index %d", errResourceMissingGVK, index)
	}

	if name == "" {
		return fmt.Errorf("%w: index %d", errResourceMissingName, index)
	}

	// Apply the resource using Server-Side Apply.
	// `ForceOwnership` is used because infracore is intended to be the sole manager of these
	// generated CAPI resources and we prefer reconcilers we don't control to fail fast if they
	// attempt to mutate the same fields. If this assumption ever changes, consider making this
	// flag configurable instead of hard-coded.
	// This will create the resource if it doesn't exist, or update it if it does.
	err := seedClient.Patch(ctx, copied, client.Apply, client.ForceOwnership, client.FieldOwner(fieldOwnerName))
	if err != nil {
		s.logger.Error("Failed to apply resource via Server-Side Apply",
			zap.String("kind", kind),
			zap.String("name", name),
			zap.String("namespace", namespace),
			zap.Error(err))

		return fmt.Errorf("failed to apply %s/%s: %w", kind, name, err)
	}

	s.logger.Info("Successfully applied CAPI resource",
		zap.Int("index", index),
		zap.String("kind", kind),
		zap.String("name", name),
		zap.String("namespace", namespace))

	return nil
}
