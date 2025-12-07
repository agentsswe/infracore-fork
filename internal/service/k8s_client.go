package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	headscalev1beta1 "github.com/infradohq/headscale-operator/api/v1beta1"
	cpv1 "github.com/k0sproject/k0smotron/api/controlplane/v1beta1"
	infrav1 "github.com/k0sproject/k0smotron/api/infrastructure/v1beta1"
	kmapi "github.com/k0sproject/k0smotron/api/k0smotron.io/v1beta1"
	traefikv1alpha1 "github.com/traefik/traefik/v3/pkg/provider/kubernetes/crd/traefikio/v1alpha1"
	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clusterv1 "sigs.k8s.io/cluster-api/api/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// K8sClientBuilder builds Kubernetes clients for seed clusters by retrieving
// kubeconfig from Secrets in the runtime cluster.
type K8sClientBuilder struct {
	runtimeClient         kubernetes.Interface
	seedNamespaceTemplate string
	logger                *zap.Logger
}

var (
	errSecretMissingKubeconfigKey         = errors.New("secret missing 'kubeconfig' key")
	errSeedNamespaceTemplatePlaceholder   = errors.New("seed namespace template must contain exactly one %s placeholder")
	errSeedNamespaceTemplateEmpty         = errors.New("seed namespace template is empty")
	errSeedNamespaceTemplateRenderedEmpty = errors.New("seed namespace template rendered empty namespace")
	errSeedClusterSlugEmpty               = errors.New("seed cluster slug is empty")
)

// validateSeedNamespaceTemplate validates that the template is non-empty and contains exactly one %s placeholder.
func validateSeedNamespaceTemplate(template string) error {
	if strings.TrimSpace(template) == "" {
		return errSeedNamespaceTemplateEmpty
	}

	if strings.Count(template, "%s") != 1 {
		return fmt.Errorf("%w: template=%q", errSeedNamespaceTemplatePlaceholder, template)
	}

	return nil
}

// NewK8sClientBuilder creates a new K8sClientBuilder.
// runtimeClient is the Kubernetes client for the cluster where this application runs.
// seedNamespaceTemplate is the namespace template where seed cluster kubeconfig Secrets are stored.
func NewK8sClientBuilder(
	runtimeClient kubernetes.Interface,
	seedNamespaceTemplate string,
	logger *zap.Logger,
) *K8sClientBuilder {
	return &K8sClientBuilder{
		runtimeClient:         runtimeClient,
		seedNamespaceTemplate: seedNamespaceTemplate,
		logger:                logger,
	}
}

// NewInClusterK8sClientBuilder creates a K8sClientBuilder using in-cluster configuration.
// This should be used when the application is running inside a Kubernetes cluster.
func NewInClusterK8sClientBuilder(seedNamespaceTemplate string, logger *zap.Logger) (*K8sClientBuilder, error) {
	err := validateSeedNamespaceTemplate(seedNamespaceTemplate)
	if err != nil {
		logger.Error("Seed namespace template validation failed", zap.Error(err))

		return nil, err
	}

	config, err := rest.InClusterConfig()
	if err != nil {
		logger.Error("Failed to get in-cluster config", zap.Error(err))

		return nil, fmt.Errorf("failed to get in-cluster config: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		logger.Error("Failed to create Kubernetes clientset from in-cluster config", zap.Error(err))

		return nil, fmt.Errorf("failed to create clientset: %w", err)
	}

	return NewK8sClientBuilder(clientset, seedNamespaceTemplate, logger), nil
}

// RuntimeClient returns the Kubernetes client for the cluster where this application runs.
func (b *K8sClientBuilder) RuntimeClient() kubernetes.Interface {
	return b.runtimeClient
}

// GetSeedClusterConfig retrieves the kubeconfig for a seed cluster from a Secret.
// The Secret name is expected to follow the pattern: <seedClusterSlug>-kubeconfig
// The kubeconfig is expected to be stored in the "kubeconfig" key of the Secret data.
func (b *K8sClientBuilder) GetSeedClusterConfig(ctx context.Context, seedClusterSlug string) (*rest.Config, error) {
	secretName := seedClusterSlug + "-kubeconfig"

	namespace, err := b.namespaceForSeed(seedClusterSlug)
	if err != nil {
		return nil, err
	}

	b.logger.Debug("Retrieving kubeconfig from Secret",
		zap.String("secret_name", secretName),
		zap.String("namespace", namespace),
		zap.String("seed_cluster_slug", seedClusterSlug))

	secret, err := b.runtimeClient.CoreV1().Secrets(namespace).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil {
		b.logger.Error("Failed to retrieve kubeconfig Secret",
			zap.String("secret_name", secretName),
			zap.String("namespace", namespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to retrieve kubeconfig secret %s/%s: %w", namespace, secretName, err)
	}

	kubeconfigData, ok := secret.Data["value"]
	if !ok {
		b.logger.Error("Secret does not contain value key",
			zap.String("secret_name", secretName),
			zap.String("namespace", namespace))

		return nil, fmt.Errorf("%w: %s/%s", errSecretMissingKubeconfigKey, namespace, secretName)
	}

	config, err := clientcmd.RESTConfigFromKubeConfig(kubeconfigData)
	if err != nil {
		b.logger.Error("Failed to parse kubeconfig",
			zap.String("secret_name", secretName),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to parse kubeconfig from secret %s: %w", secretName, err)
	}

	b.logger.Info("Successfully retrieved kubeconfig for seed cluster",
		zap.String("seed_cluster_slug", seedClusterSlug),
		zap.String("api_server", config.Host))

	return config, nil
}

// BuildClientset creates a Kubernetes clientset for a seed cluster.
func (b *K8sClientBuilder) BuildClientset(ctx context.Context, seedClusterSlug string) (kubernetes.Interface, error) {
	config, err := b.GetSeedClusterConfig(ctx, seedClusterSlug)
	if err != nil {
		return nil, err
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		b.logger.Error("Failed to create Kubernetes clientset",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to create clientset for seed cluster %s: %w", seedClusterSlug, err)
	}

	return clientset, nil
}

// BuildDynamicClient creates a controller-runtime client for a seed cluster.
// This is useful for working with custom resources and CAPI CRDs.
func (b *K8sClientBuilder) BuildDynamicClient(ctx context.Context, seedClusterSlug string) (client.Client, error) {
	config, err := b.GetSeedClusterConfig(ctx, seedClusterSlug)
	if err != nil {
		return nil, err
	}

	scheme := runtime.NewScheme()

	err = clientgoscheme.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register core kubernetes scheme: %w", err)
	}

	err = clusterv1.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register cluster api scheme: %w", err)
	}

	err = cpv1.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register k0smotron control plane scheme: %w", err)
	}

	err = infrav1.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register k0smotron infrastructure scheme: %w", err)
	}

	err = kmapi.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register k0smotron api scheme: %w", err)
	}

	err = traefikv1alpha1.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register traefik scheme: %w", err)
	}

	err = headscalev1beta1.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register headscale scheme: %w", err)
	}

	dynamicClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		b.logger.Error("Failed to create dynamic Kubernetes client",
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to create dynamic client for seed cluster %s: %w", seedClusterSlug, err)
	}

	return dynamicClient, nil
}

// BuildDynamicClientForHeadscale creates a dynamic Kubernetes client for managing Headscale CRs.
// This uses the in-cluster configuration since Headscale operator runs in the same cluster.
func (b *K8sClientBuilder) BuildDynamicClientForHeadscale(ctx context.Context) (dynamic.Interface, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		b.logger.Error("Failed to get in-cluster config for Headscale",
			zap.Error(err))

		return nil, fmt.Errorf("failed to get in-cluster config: %w", err)
	}

	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		b.logger.Error("Failed to create dynamic Kubernetes client for Headscale",
			zap.Error(err))

		return nil, fmt.Errorf("failed to create dynamic client for headscale: %w", err)
	}

	return dynamicClient, nil
}

// BuildControllerRuntimeClient creates a controller-runtime client for managing Headscale CRs.
// This uses the in-cluster configuration since Headscale operator runs in the same cluster.
func (b *K8sClientBuilder) BuildControllerRuntimeClient(ctx context.Context) (client.Client, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		b.logger.Error("Failed to get in-cluster config",
			zap.Error(err))

		return nil, fmt.Errorf("failed to get in-cluster config: %w", err)
	}

	scheme := runtime.NewScheme()

	// Add core Kubernetes types
	err = clientgoscheme.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register core kubernetes scheme: %w", err)
	}

	// Add Headscale types
	err = headscalev1beta1.AddToScheme(scheme)
	if err != nil {
		return nil, fmt.Errorf("failed to register headscale scheme: %w", err)
	}

	// Create controller-runtime client
	ctrlClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		b.logger.Error("Failed to create controller-runtime client",
			zap.Error(err))

		return nil, fmt.Errorf("failed to create controller-runtime client: %w", err)
	}

	return ctrlClient, nil
}

// VerifySecretExists checks if a kubeconfig Secret exists for the given seed cluster.
func (b *K8sClientBuilder) VerifySecretExists(ctx context.Context, seedClusterSlug string) error {
	secretName := seedClusterSlug + "-kubeconfig"

	namespace, err := b.namespaceForSeed(seedClusterSlug)
	if err != nil {
		return err
	}

	_, err = b.runtimeClient.CoreV1().Secrets(namespace).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil {
		b.logger.Warn("Kubeconfig Secret not found",
			zap.String("secret_name", secretName),
			zap.String("namespace", namespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return fmt.Errorf("kubeconfig secret %s/%s not found: %w", namespace, secretName, err)
	}

	return nil
}

// BuildWorkloadClusterClientset creates a Kubernetes clientset for a workload cluster.
// It retrieves the kubeconfig from a Secret stored in the cluster's namespace on the seed cluster.
// The Secret name follows the pattern: <clusterName>-kubeconfig with the key "value".
func (b *K8sClientBuilder) BuildWorkloadClusterClientset(ctx context.Context, seedClusterSlug, clusterNamespace, clusterName string) (kubernetes.Interface, error) {
	// First, build a clientset for the seed cluster to retrieve the workload cluster's kubeconfig
	seedClientset, err := b.BuildClientset(ctx, seedClusterSlug)
	if err != nil {
		return nil, fmt.Errorf("failed to build seed cluster clientset: %w", err)
	}

	secretName := clusterName + "-kubeconfig"

	b.logger.Debug("Retrieving workload cluster kubeconfig from Secret",
		zap.String("secret_name", secretName),
		zap.String("namespace", clusterNamespace),
		zap.String("seed_cluster_slug", seedClusterSlug))

	secret, err := seedClientset.CoreV1().Secrets(clusterNamespace).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil {
		b.logger.Error("Failed to retrieve workload cluster kubeconfig Secret",
			zap.String("secret_name", secretName),
			zap.String("namespace", clusterNamespace),
			zap.String("seed_cluster_slug", seedClusterSlug),
			zap.Error(err))

		return nil, fmt.Errorf("failed to retrieve workload cluster kubeconfig secret %s/%s: %w", clusterNamespace, secretName, err)
	}

	kubeconfigData, ok := secret.Data["value"]
	if !ok || len(kubeconfigData) == 0 {
		b.logger.Error("Secret does not contain value key or is empty",
			zap.String("secret_name", secretName),
			zap.String("namespace", clusterNamespace))

		return nil, fmt.Errorf("%w: %s/%s", errSecretMissingKubeconfigKey, clusterNamespace, secretName)
	}

	config, err := clientcmd.RESTConfigFromKubeConfig(kubeconfigData)
	if err != nil {
		b.logger.Error("Failed to parse workload cluster kubeconfig",
			zap.String("secret_name", secretName),
			zap.String("namespace", clusterNamespace),
			zap.Error(err))

		return nil, fmt.Errorf("failed to parse workload cluster kubeconfig from secret %s: %w", secretName, err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		b.logger.Error("Failed to create workload cluster Kubernetes clientset",
			zap.String("namespace", clusterNamespace),
			zap.String("cluster_name", clusterName),
			zap.Error(err))

		return nil, fmt.Errorf("failed to create workload cluster clientset: %w", err)
	}

	b.logger.Info("Successfully created clientset for workload cluster",
		zap.String("cluster_name", clusterName),
		zap.String("namespace", clusterNamespace),
		zap.String("api_server", config.Host))

	return clientset, nil
}

func (b *K8sClientBuilder) namespaceForSeed(seedClusterSlug string) (string, error) {
	if strings.TrimSpace(seedClusterSlug) == "" {
		b.logger.Error("Seed cluster slug is empty", zap.Error(errSeedClusterSlugEmpty))

		return "", errSeedClusterSlugEmpty
	}

	namespace := fmt.Sprintf(b.seedNamespaceTemplate, seedClusterSlug)
	if strings.TrimSpace(namespace) == "" {
		err := fmt.Errorf("%w: seed cluster %s", errSeedNamespaceTemplateRenderedEmpty, seedClusterSlug)
		b.logger.Error("Seed namespace template produced empty namespace", zap.String("seed_cluster_slug", seedClusterSlug), zap.Error(err))

		return "", err
	}

	return namespace, nil
}
