package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	headscalev1beta1 "github.com/infradohq/headscale-operator/api/v1beta1"
	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	errClusterNil        = errors.New("cluster cannot be nil")
	errNamespaceRequired = errors.New("namespace is required")
)

// HeadscaleService handles Headscale user and preauth key lifecycle operations via Kubernetes CRDs.
// Each cluster gets its own Headscale resources in its own namespace (cluster.UUID.String()).
type HeadscaleService struct {
	k8sClientBuilder *K8sClientBuilder
	client           client.Client
	logger           *zap.Logger
}

// NewHeadscaleService creates a new HeadscaleService with the provided configuration.
func NewHeadscaleService(k8sClientBuilder *K8sClientBuilder, logger *zap.Logger) (*HeadscaleService, error) {
	// Build the controller-runtime client for Headscale CRs
	dynamicClient, err := k8sClientBuilder.BuildControllerRuntimeClient(context.Background())
	if err != nil {
		logger.Error("Failed to build controller-runtime client for Headscale",
			zap.Error(err))

		return nil, fmt.Errorf("failed to build controller-runtime client: %w", err)
	}

	return &HeadscaleService{
		k8sClientBuilder: k8sClientBuilder,
		client:           dynamicClient,
		logger:           logger,
	}, nil
}

// UserExists checks whether a HeadscaleUser has been created for the given cluster.
// namespace should be the cluster's namespace (cluster.UUID.String()).
// seedClusterSlug is the slug of the seed cluster where the HeadscaleUser exists.
// Returns true if the user exists, false otherwise.
func (s *HeadscaleService) UserExists(ctx context.Context, cluster *domain.Cluster, namespace, seedClusterSlug string) (bool, error) {
	if cluster == nil {
		return false, errClusterNil
	}

	if namespace == "" {
		return false, errNamespaceRequired
	}

	// Build a dynamic client for the seed cluster
	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return false, fmt.Errorf("failed to build dynamic client for seed cluster: %w", err)
	}

	user := &headscalev1beta1.HeadscaleUser{}

	err = dynamicClient.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      domain.HeadscaleUsername,
	}, user)
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.logger.Debug("HeadscaleUser not found",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("username", domain.HeadscaleUsername),
				zap.String("namespace", namespace))

			return false, nil
		}

		s.logger.Error("Failed to check if HeadscaleUser exists",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("username", domain.HeadscaleUsername),
			zap.String("namespace", namespace),
			zap.Error(err))

		return false, fmt.Errorf("failed to check headscale user existence: %w", err)
	}

	userCreated := user.Status.UserID != ""
	if !userCreated {
		s.logger.Debug("HeadscaleUser exists but not yet created in Headscale",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("username", domain.HeadscaleUsername),
			zap.String("namespace", namespace))
	}

	return userCreated, nil
}

// CreatePreAuthKey creates a HeadscalePreAuthKey CR for the given cluster.
// The preauth key allows nodes to join the cluster's Headscale network.
// namespace should be the cluster's namespace (cluster.UUID.String()).
// keyName is the name for the PreAuthKey CR and the resulting secret.
// seedClusterSlug is the slug of the seed cluster where the HeadscalePreAuthKey should be created.
// expirationDuration specifies how long the key will be valid.
// reusable indicates if the key can be used multiple times.
// ephemeral indicates if nodes using this key should be ephemeral.
func (s *HeadscaleService) CreatePreAuthKey(ctx context.Context, cluster *domain.Cluster, namespace, keyName, seedClusterSlug string, expirationDuration time.Duration, reusable, ephemeral bool) (string, error) {
	if cluster == nil {
		return "", errClusterNil
	}

	if namespace == "" {
		return "", errNamespaceRequired
	}

	// Build a dynamic client for the seed cluster
	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", fmt.Errorf("failed to build dynamic client for seed cluster: %w", err)
	}

	secretName := keyName

	// Build the HeadscalePreAuthKey CR
	preAuthKey := &headscalev1beta1.HeadscalePreAuthKey{
		ObjectMeta: metav1.ObjectMeta{
			Name:      keyName,
			Namespace: namespace,
			Labels: map[string]string{
				"app.kubernetes.io/managed-by":         "infracore",
				"infracore.infrado.cloud/cluster-uuid": cluster.UUID.String(),
				"infracore.infrado.cloud/cluster-name": cluster.Name,
			},
		},
		Spec: headscalev1beta1.HeadscalePreAuthKeySpec{
			HeadscaleRef:     domain.HeadscaleInstanceName,
			HeadscaleUserRef: domain.HeadscaleUsername,
			Expiration:       expirationDuration.String(),
			Reusable:         reusable,
			Ephemeral:        ephemeral,
			SecretName:       secretName,
		},
	}

	// Create the HeadscalePreAuthKey
	err = dynamicClient.Create(ctx, preAuthKey)
	if err != nil {
		s.logger.Error("Failed to create HeadscalePreAuthKey",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("key_name", keyName),
			zap.String("namespace", namespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", fmt.Errorf("failed to create headscale preauth key: %w", err)
	}

	s.logger.Info("Successfully created HeadscalePreAuthKey",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("key_name", keyName),
		zap.String("secret_name", secretName),
		zap.String("namespace", namespace),
		zap.String("seed_cluster_slug", seedClusterSlug),
		zap.Duration("expiration", expirationDuration),
		zap.Bool("reusable", reusable),
		zap.Bool("ephemeral", ephemeral))

	// Return the secret name where the key will be stored
	return secretName, nil
}

// DeletePreAuthKey deletes a HeadscalePreAuthKey CR.
// This is used for cleanup when token creation fails partially.
func (s *HeadscaleService) DeletePreAuthKey(ctx context.Context, namespace, keyName, seedClusterSlug string) error {
	if namespace == "" {
		return errNamespaceRequired
	}

	// Build a dynamic client for the seed cluster
	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return fmt.Errorf("failed to build dynamic client for seed cluster: %w", err)
	}

	preAuthKey := &headscalev1beta1.HeadscalePreAuthKey{
		ObjectMeta: metav1.ObjectMeta{
			Name:      keyName,
			Namespace: namespace,
		},
	}

	err = dynamicClient.Delete(ctx, preAuthKey)
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.logger.Debug("HeadscalePreAuthKey not found during deletion, already cleaned up",
				zap.String("key_name", keyName),
				zap.String("namespace", namespace))

			return nil
		}

		s.logger.Error("Failed to delete HeadscalePreAuthKey",
			zap.String("key_name", keyName),
			zap.String("namespace", namespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return fmt.Errorf("failed to delete headscale preauth key: %w", err)
	}

	s.logger.Info("Successfully deleted HeadscalePreAuthKey",
		zap.String("key_name", keyName),
		zap.String("namespace", namespace),
		zap.String("seed_cluster_slug", seedClusterSlug))

	return nil
}
