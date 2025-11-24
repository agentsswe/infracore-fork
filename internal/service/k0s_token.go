package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/infradohq/infracore/internal/domain"
	kmapi "github.com/k0sproject/k0smotron/api/k0smotron.io/v1beta1"
	"go.uber.org/zap"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	errK0sClusterNil        = errors.New("cluster cannot be nil")
	errK0sNamespaceRequired = errors.New("namespace is required")
	errK0sTokenNameRequired = errors.New("token name is required")
	errK0sSecretMissing     = errors.New("k0s token secret missing token data")
)

// ErrK0sJoinTokenNotReady indicates that the k0s join token secret has not been created yet.
var ErrK0sJoinTokenNotReady = errors.New("k0s join token not ready")

// K0sTokenService handles k0s join token lifecycle operations via Kubernetes CRDs.
type K0sTokenService struct {
	k8sClientBuilder *K8sClientBuilder
	logger           *zap.Logger
}

// NewK0sTokenService creates a new K0sTokenService with the provided configuration.
func NewK0sTokenService(k8sClientBuilder *K8sClientBuilder, logger *zap.Logger) *K0sTokenService {
	return &K0sTokenService{
		k8sClientBuilder: k8sClientBuilder,
		logger:           logger,
	}
}

// CreateJoinToken creates a JoinTokenRequest CR for the given cluster.
// The join token allows worker nodes to join the k0s cluster.
// namespace should be the cluster's namespace (cluster.UUID.String()).
// tokenName is the name for the JoinTokenRequest CR.
// seedClusterSlug is the slug of the seed cluster where the JoinTokenRequest should be created.
// expirationDuration specifies how long the token will be valid.
func (s *K0sTokenService) CreateJoinToken(ctx context.Context, cluster *domain.Cluster, namespace, tokenName, seedClusterSlug string, expirationDuration time.Duration) (string, error) {
	if cluster == nil {
		return "", errK0sClusterNil
	}

	if namespace == "" {
		return "", errK0sNamespaceRequired
	}

	if tokenName == "" {
		return "", errK0sTokenNameRequired
	}

	// Build a dynamic client for the seed cluster
	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", fmt.Errorf("failed to build dynamic client for seed cluster: %w", err)
	}

	// Build the JoinTokenRequest CR
	joinTokenRequest := &kmapi.JoinTokenRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      tokenName,
			Namespace: namespace,
			Labels: map[string]string{
				"app.kubernetes.io/managed-by":         "infracore",
				"infracore.infrado.cloud/cluster-uuid": cluster.UUID.String(),
				"infracore.infrado.cloud/cluster-name": cluster.Name,
			},
		},
		Spec: kmapi.JoinTokenRequestSpec{
			ClusterRef: kmapi.ClusterRef{
				Name:      cluster.Name,
				Namespace: namespace,
			},
			Expiry: expirationDuration.String(),
			Role:   "worker",
		},
	}

	// Create the JoinTokenRequest
	err = dynamicClient.Create(ctx, joinTokenRequest)
	if err != nil {
		s.logger.Error("Failed to create JoinTokenRequest",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("token_name", tokenName),
			zap.String("namespace", namespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", fmt.Errorf("failed to create k0s join token: %w", err)
	}

	s.logger.Info("Successfully created JoinTokenRequest",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("token_name", tokenName),
		zap.String("namespace", namespace),
		zap.String("seed_cluster_slug", seedClusterSlug),
		zap.Duration("expiration", expirationDuration))

	// Return the token name - the token will be available via the JoinTokenRequest status
	return tokenName, nil
}

// DeleteJoinToken deletes a JoinTokenRequest CR.
// This is used for cleanup when token creation fails partially.
func (s *K0sTokenService) DeleteJoinToken(ctx context.Context, namespace, tokenName, seedClusterSlug string) error {
	if namespace == "" {
		return errK0sNamespaceRequired
	}

	if tokenName == "" {
		return errK0sTokenNameRequired
	}

	// Build a dynamic client for the seed cluster
	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return fmt.Errorf("failed to build dynamic client for seed cluster: %w", err)
	}

	joinTokenRequest := &kmapi.JoinTokenRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      tokenName,
			Namespace: namespace,
		},
	}

	err = dynamicClient.Delete(ctx, joinTokenRequest)
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.logger.Debug("JoinTokenRequest not found during deletion, already cleaned up",
				zap.String("token_name", tokenName),
				zap.String("namespace", namespace))

			return nil
		}

		s.logger.Error("Failed to delete JoinTokenRequest",
			zap.String("token_name", tokenName),
			zap.String("namespace", namespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return fmt.Errorf("failed to delete k0s join token: %w", err)
	}

	s.logger.Info("Successfully deleted JoinTokenRequest",
		zap.String("token_name", tokenName),
		zap.String("namespace", namespace),
		zap.String("seed_cluster_slug", seedClusterSlug))

	return nil
}

// GetJoinTokenValue fetches the k0s join token Secret and returns the decoded token string.
func (s *K0sTokenService) GetJoinTokenValue(ctx context.Context, namespace, tokenName, seedClusterSlug string) (string, error) {
	if namespace == "" {
		return "", errK0sNamespaceRequired
	}

	if tokenName == "" {
		return "", errK0sTokenNameRequired
	}

	clientset, err := s.k8sClientBuilder.BuildClientset(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build clientset for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", fmt.Errorf("failed to build clientset for seed cluster: %w", err)
	}

	secret, err := clientset.CoreV1().Secrets(namespace).Get(ctx, tokenName, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.logger.Debug("k0s join token secret not found yet",
				zap.String("namespace", namespace),
				zap.String("token_name", tokenName),
				zap.String("seed_cluster_slug", seedClusterSlug))

			return "", ErrK0sJoinTokenNotReady
		}

		s.logger.Error("Failed to fetch k0s join token secret",
			zap.String("namespace", namespace),
			zap.String("token_name", tokenName),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", fmt.Errorf("failed to fetch k0s join token secret %s/%s: %w", namespace, tokenName, err)
	}

	tokenData, ok := secret.Data["token"]
	if !ok || len(tokenData) == 0 {
		s.logger.Error("k0s join token secret missing token data",
			zap.String("namespace", namespace),
			zap.String("token_name", tokenName))

		return "", errK0sSecretMissing
	}

	return string(tokenData), nil
}

// JoinTokenExists checks whether a JoinTokenRequest CR exists for the given namespace/token.
func (s *K0sTokenService) JoinTokenExists(ctx context.Context, namespace, tokenName, seedClusterSlug string) (bool, error) {
	if namespace == "" {
		return false, errK0sNamespaceRequired
	}

	if tokenName == "" {
		return false, errK0sTokenNameRequired
	}

	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return false, fmt.Errorf("failed to build dynamic client for seed cluster: %w", err)
	}

	joinToken := &kmapi.JoinTokenRequest{}

	err = dynamicClient.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      tokenName,
	}, joinToken)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}

		s.logger.Error("Failed to check JoinTokenRequest existence",
			zap.String("namespace", namespace),
			zap.String("token_name", tokenName),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return false, fmt.Errorf("failed to check k0s join token existence: %w", err)
	}

	return true, nil
}
