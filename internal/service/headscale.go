package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"time"

	headscalev1beta1 "github.com/infradohq/headscale-operator/api/v1beta1"
	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/domain"
	hsv1 "github.com/juanfont/headscale/gen/go/headscale/v1"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	errClusterNil                 = errors.New("cluster cannot be nil")
	errNamespaceRequired          = errors.New("namespace is required")
	errHeadscaleSecretRequired    = errors.New("headscale secret name is required")
	errHeadscaleSecretMissing     = errors.New("headscale secret missing key data")
	errSeedClusterRequired        = errors.New("seed cluster reference is required")
	errHeadscaleAPIKeyDataMissing = errors.New("headscale API key secret missing 'api-key' data")
)

// ErrHeadscaleKeyNotReady indicates that the Headscale preauth key secret is not yet available.
var ErrHeadscaleKeyNotReady = errors.New("headscale preauth key not ready")

// HeadscaleService handles Headscale user and preauth key lifecycle operations via Kubernetes CRDs.
// Each cluster gets its own Headscale resources in its own namespace (cluster.UUID.String()).
type HeadscaleService struct {
	cfg              *config.Config
	k8sClientBuilder *K8sClientBuilder
	client           client.Client
	logger           *zap.Logger
}

// NewHeadscaleService creates a new HeadscaleService with the provided configuration.
func NewHeadscaleService(cfg *config.Config, k8sClientBuilder *K8sClientBuilder, logger *zap.Logger) (*HeadscaleService, error) {
	// Build the controller-runtime client for Headscale CRs
	dynamicClient, err := k8sClientBuilder.BuildControllerRuntimeClient(context.Background())
	if err != nil {
		logger.Error("Failed to build controller-runtime client for Headscale",
			zap.Error(err))

		return nil, fmt.Errorf("failed to build controller-runtime client: %w", err)
	}

	return &HeadscaleService{
		cfg:              cfg,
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

// GetPreAuthKeyValue fetches the Headscale pre-auth key Secret and returns the decoded key value.
func (s *HeadscaleService) GetPreAuthKeyValue(ctx context.Context, namespace, secretName, seedClusterSlug string) (string, error) {
	if namespace == "" {
		return "", errNamespaceRequired
	}

	if secretName == "" {
		return "", errHeadscaleSecretRequired
	}

	clientset, err := s.k8sClientBuilder.BuildClientset(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build clientset for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", fmt.Errorf("failed to build clientset for seed cluster: %w", err)
	}

	secret, err := clientset.CoreV1().Secrets(namespace).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.logger.Debug("Headscale preauth secret not found yet",
				zap.String("namespace", namespace),
				zap.String("secret_name", secretName),
				zap.String("seed_cluster_slug", seedClusterSlug))

			return "", ErrHeadscaleKeyNotReady
		}

		s.logger.Error("Failed to fetch Headscale preauth secret",
			zap.String("namespace", namespace),
			zap.String("secret_name", secretName),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return "", fmt.Errorf("failed to fetch headscale preauth secret %s/%s: %w", namespace, secretName, err)
	}

	keyData, ok := secret.Data["key"]
	if !ok || len(keyData) == 0 {
		s.logger.Error("Headscale preauth secret missing key data",
			zap.String("namespace", namespace),
			zap.String("secret_name", secretName))

		return "", errHeadscaleSecretMissing
	}

	return string(keyData), nil
}

// PreAuthKeyExists checks whether the HeadscalePreAuthKey CR already exists for the given namespace/token.
func (s *HeadscaleService) PreAuthKeyExists(ctx context.Context, namespace, keyName, seedClusterSlug string) (bool, error) {
	if namespace == "" {
		return false, errNamespaceRequired
	}

	if keyName == "" {
		return false, errHeadscaleSecretRequired
	}

	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return false, fmt.Errorf("failed to build dynamic client for seed cluster: %w", err)
	}

	preAuthKey := &headscalev1beta1.HeadscalePreAuthKey{}

	err = dynamicClient.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      keyName,
	}, preAuthKey)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}

		s.logger.Error("Failed to check HeadscalePreAuthKey existence",
			zap.String("namespace", namespace),
			zap.String("key_name", keyName),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return false, fmt.Errorf("failed to check headscale preauth key existence: %w", err)
	}

	return true, nil
}

// ListPreAuthKeys lists all HeadscalePreAuthKey CRs in the given namespace.
func (s *HeadscaleService) ListPreAuthKeys(ctx context.Context, namespace, seedClusterSlug string) (*headscalev1beta1.HeadscalePreAuthKeyList, error) {
	if namespace == "" {
		return nil, errNamespaceRequired
	}

	dynamicClient, err := s.k8sClientBuilder.BuildDynamicClient(ctx, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to build dynamic client for seed cluster",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to build dynamic client for seed cluster: %w", err)
	}

	preAuthKeyList := &headscalev1beta1.HeadscalePreAuthKeyList{}

	err = dynamicClient.List(ctx, preAuthKeyList, &client.ListOptions{
		Namespace: namespace,
	})
	if err != nil {
		s.logger.Error("Failed to list HeadscalePreAuthKeys",
			zap.String("namespace", namespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to list headscale preauth keys: %w", err)
	}

	s.logger.Debug("Successfully listed HeadscalePreAuthKeys",
		zap.String("namespace", namespace),
		zap.String("seed_cluster_slug", seedClusterSlug),
		zap.Int("count", len(preAuthKeyList.Items)))

	return preAuthKeyList, nil
}

// ListNodes lists all nodes in the Headscale instance for the given cluster.
// It retrieves the API key from the headscale-api-key secret and calls the Headscale gRPC API
// via the external gRPC endpoint exposed through Traefik.
func (s *HeadscaleService) ListNodes(ctx context.Context, cluster *domain.Cluster) ([]*hsv1.Node, error) {
	if cluster == nil {
		return nil, errClusterNil
	}

	if cluster.SeedCluster == nil {
		return nil, errSeedClusterRequired
	}

	namespace := cluster.GetNamespace()
	seedClusterSlug := cluster.SeedCluster.Slug

	// Get the API key from the secret
	apiKey, err := s.getAPIKey(ctx, namespace, seedClusterSlug)
	if err != nil {
		s.logger.Error("Failed to get Headscale API key",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("namespace", namespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to get headscale API key: %w", err)
	}

	// Build the external gRPC service address using the domain template
	// The gRPC endpoint is exposed on the same host as HTTP, routed by Content-Type header
	headscaleHost := domain.GetHeadscaleHost(cluster, cluster.SeedCluster, s.cfg.Kubernetes.Workload.Headscale.DomainTemplate)
	grpcAddr := headscaleHost + ":443"

	// Create gRPC connection with TLS credentials and API key interceptor
	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	conn, err := grpc.NewClient(
		grpcAddr,
		grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)),
		grpc.WithUnaryInterceptor(s.apiKeyInterceptor(apiKey)),
	)
	if err != nil {
		s.logger.Error("Failed to create gRPC connection to Headscale",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("grpc_addr", grpcAddr),
			zap.Error(err))

		return nil, fmt.Errorf("failed to connect to headscale gRPC: %w", err)
	}

	defer func() {
		closeErr := conn.Close()
		if closeErr != nil {
			s.logger.Error("Failed to close gRPC connection",
				zap.Error(closeErr))
		}
	}()

	// Create the gRPC client
	client := hsv1.NewHeadscaleServiceClient(conn)

	// Call ListNodes
	resp, err := client.ListNodes(ctx, &hsv1.ListNodesRequest{})
	if err != nil {
		s.logger.Error("Failed to list nodes from Headscale",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("namespace", namespace),
			zap.Error(err))

		return nil, fmt.Errorf("failed to list nodes from headscale: %w", err)
	}

	nodes := resp.GetNodes()

	s.logger.Debug("Successfully listed nodes from Headscale",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("namespace", namespace),
		zap.Int("count", len(nodes)))

	return nodes, nil
}

// apiKeyInterceptor creates a unary interceptor that adds the API key to the request context.
func (s *HeadscaleService) apiKeyInterceptor(apiKey string) grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		req, reply any,
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		if apiKey != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+apiKey)
		}

		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

// getAPIKey retrieves the Headscale API key from the secret in the cluster's namespace.
func (s *HeadscaleService) getAPIKey(ctx context.Context, namespace, seedClusterSlug string) (string, error) {
	// headscaleAPIKeySecretName is the default name of the secret containing the Headscale API key.
	const headscaleAPIKeySecretName = "headscale-api-key" //nolint:gosec // This is not a credential, just a secret name

	if namespace == "" {
		return "", errNamespaceRequired
	}

	clientset, err := s.k8sClientBuilder.BuildClientset(ctx, seedClusterSlug)
	if err != nil {
		return "", fmt.Errorf("failed to build clientset for seed cluster: %w", err)
	}

	secret, err := clientset.CoreV1().Secrets(namespace).Get(ctx, headscaleAPIKeySecretName, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return "", fmt.Errorf("headscale API key secret not found: %w", err)
		}

		return "", fmt.Errorf("failed to fetch headscale API key secret: %w", err)
	}

	apiKey, ok := secret.Data["api-key"]
	if !ok || len(apiKey) == 0 {
		return "", errHeadscaleAPIKeyDataMissing
	}

	return string(apiKey), nil
}
