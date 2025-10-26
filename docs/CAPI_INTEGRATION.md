# CAPI Integration Guide

This document describes how the infracore application integrates with Cluster API (CAPI) to create and manage Kubernetes clusters on seed clusters.

## Overview

The CAPI integration allows infracore to:
- Connect to remote seed clusters using kubeconfig retrieved from Kubernetes Secrets
- Apply CAPI Custom Resource Definitions (CRDs) to seed clusters
- Manage the lifecycle of CAPI resources (create, update, delete)

## Architecture

### Components

1. **K8sClientBuilder** (`internal/service/k8s_client.go`)
   - Retrieves kubeconfig from Kubernetes Secrets in the runtime cluster
   - Builds Kubernetes clients for seed clusters
   - Supports both standard clientset and controller-runtime dynamic clients

2. **Workload Composer** (`internal/service/workload`)
   - `TemplateFactory` (`factory.go`): materialises a typed workload template from domain models
   - `Builder` (`builder.go`): renders typed Cluster API objects (Cluster, KubeadmControlPlane, MachineDeployments, etc.)
   - `Composer` (`composer.go`): ties the factory and builder together to return `[]client.Object`

3. **CAPIApplierService** (`internal/service/capi_applier.go`)
   - Applies typed controller-runtime objects to the seed cluster via Server-Side Apply
   - Validates objects before application
   - Supports both apply and delete operations

### Flow

```
ClusterService.CreateCluster()
    ↓
1. Validate cluster version and plan
2. Select best seed cluster (placement)
3. Reserve resources on seed cluster
4. Persist cluster to database
    ↓
5. Retrieve seed cluster kubeconfig from Secret
    ↓ (K8sClientBuilder)
6. Compose typed CAPI objects for the workload cluster
    ↓ (Workload Composer)
7. Apply typed CAPI objects to the seed cluster
    ↓ (CAPIApplierService)
8. Return created cluster
```

## Configuration

### Application Configuration

Add the following to your `config.yaml`:

```yaml
kubernetes:
  # Namespace where seed cluster kubeconfig Secrets are stored
  seedNamespaceTemplate: "seed-cluster-%s"
```

For production deployments, set the namespace template that matches where your controllers create per-seed namespaces:

```yaml
kubernetes:
  seedNamespaceTemplate: "seed-cluster-%s"
```

### Environment Variables

The configuration can also be set via environment variables:

```bash
export KUBERNETES_SEEDNAMESPACETEMPLATE="seed-cluster-%s"
```

## Kubeconfig Secret Format

The application expects kubeconfig Secrets to exist with the following naming convention:

```
<seed-cluster-slug>-kubeconfig
```

Example: If your seed cluster slug is `us-west-seed-1`, the Secret should be named `us-west-seed-1-kubeconfig`.

### Secret Structure

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: us-west-seed-1-kubeconfig
  namespace: seed-cluster-us-west-seed-1
type: Opaque
data:
  kubeconfig: <base64-encoded-kubeconfig>
```

The `kubeconfig` key must contain a valid Kubernetes configuration file.

## Service Account Permissions

When running in-cluster, the application requires the following RBAC permissions:

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: infracore
  namespace: infracore-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: infracore-secret-reader
rules:
- apiGroups: [""]
  resources: ["secrets"]
  verbs: ["get", "list"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: infracore-secret-reader
subjects:
- kind: ServiceAccount
  name: infracore
  namespace: infracore-system
roleRef:
  kind: ClusterRole
  name: infracore-secret-reader
  apiGroup: rbac.authorization.k8s.io
```

## Usage

### Generating workload manifests

The workload composer now emits a fixed set of K0smotron resources. You can override defaults (such as the public domain suffix or services CIDR) by passing a config when constructing it:

```go
import (
    "context"

    "github.com/infradohq/infracore/internal/domain"
    "github.com/infradohq/infracore/internal/service/workload"
    "sigs.k8s.io/controller-runtime/pkg/client"
)

func buildWorkloadBundle(cluster *domain.Cluster) ([]client.Object, error) {
    composer := workload.NewComposer(workload.Config{
        DomainSuffix: "cluster.infrado.cloud",
        ServiceCIDR:  "10.128.0.0/12",
    })

    return composer.Compose(context.Background(), cluster)
}
```

### Applying custom bundles manually

When you need to re-apply or reconcile resources outside of the creation flow, reuse the applier with the typed objects returned by the bundle:

```go
objects, err := buildWorkloadBundle(cluster)
if err != nil {
    return err
}

if err := capiApplier.ApplyCAPIResources(ctx, seedClusterSlug, objects); err != nil {
    return err
}
```

## Testing

### Local Development

Use a local Kubernetes cluster (for example, kind or minikube) and deploy infracore inside it. The application requires in-cluster configuration and will exit if Kubernetes credentials are unavailable.

### Integration Testing

1. Set up a Kubernetes cluster to run infracore
2. Create kubeconfig Secrets for your seed clusters
3. Deploy infracore with appropriate RBAC permissions
4. Create a cluster via the API
5. Verify control plane resources are created on the seed cluster:

```bash
kubectl --kubeconfig=/path/to/seed-kubeconfig get clusters
kubectl --kubeconfig=/path/to/seed-kubeconfig get k0smotroncontrolplanes.controlplane.cluster.x-k8s.io
kubectl --kubeconfig=/path/to/seed-kubeconfig get remoteclusters.infrastructure.cluster.x-k8s.io
kubectl --kubeconfig=/path/to/seed-kubeconfig get ingressroutetcps.traefik.io -n <cluster-namespace>
```

## API Methods

### ClusterService Methods

#### `ApplyCAPIResourcesForCluster`
Applies CAPI resources for an existing cluster.

```go
func (s *ClusterService) ApplyCAPIResourcesForCluster(
    ctx context.Context,
    cluster *domain.Cluster,
    resources []client.Object,
) error
```

**Usage:**
```go
err := clusterService.ApplyCAPIResourcesForCluster(ctx, cluster, objects)
```

#### `DeleteCAPIResourcesForCluster`
Deletes CAPI resources from the seed cluster.

```go
func (s *ClusterService) DeleteCAPIResourcesForCluster(
    ctx context.Context,
    cluster *domain.Cluster,
    resources []client.Object,
) error
```

**Usage:**
```go
err := clusterService.DeleteCAPIResourcesForCluster(ctx, cluster, objects)
```

### CAPIApplierService Methods

#### `ApplyCAPIResources`
Applies CAPI resources to a seed cluster.

```go
func (s *CAPIApplierService) ApplyCAPIResources(
    ctx context.Context,
    seedClusterSlug string,
    resources []client.Object,
) error
```

#### `ValidateResources`
Validates CAPI resources before applying.

```go
func (s *CAPIApplierService) ValidateResources(
    resources []client.Object,
) error
```

#### `DeleteCAPIResources`
Deletes CAPI resources from a seed cluster.

```go
func (s *CAPIApplierService) DeleteCAPIResources(
    ctx context.Context,
    seedClusterSlug string,
    resources []client.Object,
) error
```

### K8sClientBuilder Methods

#### `GetSeedClusterConfig`
Retrieves the kubeconfig for a seed cluster from a Secret.

```go
func (b *K8sClientBuilder) GetSeedClusterConfig(
    ctx context.Context,
    seedClusterSlug string,
) (*rest.Config, error)
```

#### `BuildClientset`
Creates a standard Kubernetes clientset for a seed cluster.

```go
func (b *K8sClientBuilder) BuildClientset(
    ctx context.Context,
    seedClusterSlug string,
) (kubernetes.Interface, error)
```

#### `BuildDynamicClient`
Creates a controller-runtime client for working with CRDs.

```go
func (b *K8sClientBuilder) BuildDynamicClient(
    ctx context.Context,
    seedClusterSlug string,
) (client.Client, error)
```

#### `VerifySecretExists`
Checks if a kubeconfig Secret exists for a seed cluster.

```go
func (b *K8sClientBuilder) VerifySecretExists(
    ctx context.Context,
    seedClusterSlug string,
) error
```

## Future Enhancements

The current implementation provides the foundation for CAPI integration. Future enhancements could include:

1. **CAPI Resource Templates**: Pre-defined templates for different cluster types and providers
2. **Status Monitoring**: Watch CAPI resources and update cluster status in the database
3. **Seed Cluster Provisioning**: Automate the creation of seed clusters and their kubeconfig Secrets
4. **Multi-Provider Support**: Support for AWS, GCP, Azure, and other infrastructure providers
5. **Resource Validation**: More sophisticated validation of CAPI resources before application
6. **Rollback Mechanisms**: Automatic rollback of CAPI resources on failure
7. **Resource Customization**: API endpoints to allow users to customize CAPI resources

## Troubleshooting

### Error: "failed to get in-cluster config"
- Verify the application is deployed inside a Kubernetes cluster (Pods have access to the in-cluster API)
- Ensure the ServiceAccount used by infracore is properly configured with access to the Kubernetes API

### Error: "kubeconfig secret not found"
- Verify the Secret exists in the configured namespace
- Check the Secret name matches the pattern: `<seed-cluster-slug>-kubeconfig`
- Ensure the application's ServiceAccount has permissions to read Secrets

### Error: "failed to apply resource via Server-Side Apply"
- Verify the seed cluster is accessible from the runtime cluster
- Check that CAPI CRDs are installed on the seed cluster
- Ensure the kubeconfig has sufficient permissions to create resources

### CAPI Resources Not Being Applied
- Confirm infracore successfully initialized the Kubernetes client (look for `Initialized CAPI workload components` in the logs)
- Ensure the workload bundle contains objects (at least Cluster, KubeadmControlPlane, and MachineDeployments)
- Check application logs for errors or warnings

## References

- [Cluster API Documentation](https://cluster-api.sigs.k8s.io/)
- [Kubernetes Client-Go](https://github.com/kubernetes/client-go)
- [Controller-Runtime](https://github.com/kubernetes-sigs/controller-runtime)
- [Server-Side Apply](https://kubernetes.io/docs/reference/using-api/server-side-apply/)
