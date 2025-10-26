# CAPI Integration Implementation Summary

## Overview

This document summarizes the implementation of CAPI (Cluster API) CRD creation functionality for the infracore application. The implementation allows infracore to apply CAPI resources to remote seed clusters using kubeconfig retrieved from Kubernetes Secrets.

## What Was Implemented

### 1. Dependencies Added

Added the following Kubernetes-related dependencies to `go.mod`:

- `k8s.io/client-go@v0.31.0` - Kubernetes client library
- `k8s.io/api@v0.31.0` - Kubernetes API types
- `k8s.io/apimachinery@v0.31.0` - Kubernetes API machinery
- `sigs.k8s.io/cluster-api@v1.8.0` - Cluster API types

### 2. New Files Created

#### `/internal/service/k8s_client.go`
- `K8sClientBuilder` service: Retrieves kubeconfig from Secrets and builds Kubernetes clients
- Methods:
  - `GetSeedClusterConfig()`: Retrieves kubeconfig from Secret
  - `BuildClientset()`: Creates standard Kubernetes clientset
  - `BuildDynamicClient()`: Creates controller-runtime client for CRDs
  - `VerifySecretExists()`: Validates Secret existence
  - `NewInClusterK8sClientBuilder()`: Factory for in-cluster configuration

#### `/internal/service/capi_applier.go`
- `CAPIApplierService`: Applies CAPI CRDs to seed clusters
- Methods:
  - `ApplyCAPIResources()`: Applies resources using Server-Side Apply
  - `ValidateResources()`: Validates resource structure
  - `DeleteCAPIResources()`: Deletes CAPI resources from seed cluster
  - `applyResource()`: Internal method for applying individual resources

#### `/internal/service/workload`
- `composer.go`: Generates K0smotron control plane resources, RemoteCluster, and Traefik ingress routes

#### `/docs/CAPI_INTEGRATION.md`
- Comprehensive documentation covering:
  - Architecture overview
  - Configuration guide
  - Usage examples
  - API reference
  - Troubleshooting guide

### 3. Modified Files

#### `/internal/config/config.go`
Added Kubernetes configuration section:
```go
Kubernetes struct {
    SeedNamespaceTemplate string  // Namespace template for kubeconfig Secrets
}
```

#### `/internal/domain/errors.go`
Added CAPI-related error:
```go
ErrCAPIApplierNotConfigured = errors.New("CAPI applier not configured")
```

#### `/internal/service/cluster.go`
- Added `workloadComposer` dependency to `ClusterService`
- `CreateCluster()` composes typed workload resources and applies them after persistence
- Helper methods updated to accept typed `[]client.Object` resources

#### `/cmd/infracore/main.go`
- Always initializes the in-cluster Kubernetes client builder and CAPI applier
- Application startup fails fast if Kubernetes integration cannot be established

#### `/config.yaml`
Added Kubernetes configuration:
```yaml
kubernetes:
  seedNamespaceTemplate: "seed-cluster-%s"
```

## Key Design Decisions

### 1. Secret Naming Convention
Kubeconfig Secrets must follow the pattern: `<seed-cluster-slug>-kubeconfig`

**Rationale**: Provides predictable, consistent naming that ties directly to the seed cluster identifier.

### 2. Minimal K0smotron Footprint
Workload resources currently consist of a `RemoteCluster`, a `K0smotronControlPlane`, the owning `Cluster`, and Traefik ingress routes. No machine deployments are created during cluster provisioning.

**Rationale**: Provides a small, extendable foundation focused on the control plane while keeping worker provisioning out of the initial workflow.

### 3. Server-Side Apply
Uses Kubernetes Server-Side Apply for resource creation.

**Rationale**: 
- Idempotent operations (safe to retry)
- Automatic conflict resolution
- Better support for shared resource management

### 4. Mandatory Kubernetes Integration
Application always runs with Kubernetes integration and fails fast if in-cluster configuration cannot be established.

### 5. No Automatic Rollback
CAPI resource application failures are logged but don't rollback cluster database creation.

**Rationale**: Allows for manual intervention and debugging. Can be enhanced later with more sophisticated rollback logic.

## What You Need to Do Next

### 1. Provide provider-specific infrastructure details

Extend the composer (or wrap it) to emit provider-specific resources if you need anything beyond the default `RemoteCluster`, control plane, and ingress routes.

### 2. Create Kubeconfig Secrets

For each seed cluster, create a Secret containing its kubeconfig:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: <seed-slug>-kubeconfig
  namespace: default  # or your configured namespace
type: Opaque
data:
  kubeconfig: <base64-encoded-kubeconfig>
```

### 3. Configure RBAC

When deploying to Kubernetes, ensure the ServiceAccount has permissions to read Secrets:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: infracore-secret-reader
  namespace: default
rules:
- apiGroups: [""]
  resources: ["secrets"]
  verbs: ["get", "list"]
```

### 4. Update Configuration

When deploying to Kubernetes, set:

```yaml
kubernetes:
  seedNamespaceTemplate: "seed-cluster-%s"  # adjust template to match your naming convention
```

### 5. Test the Integration

1. Deploy infracore to a Kubernetes cluster
2. Create kubeconfig Secrets for your seed clusters
3. Create a cluster via the API
4. Verify CAPI resources are created on the seed cluster

## Architecture Flow

```
User creates cluster via API
         ↓
ClusterHandler.CreateCluster
         ↓
ClusterService.CreateCluster
         ↓
    [Database operations]
         ↓
K8sClientBuilder.GetSeedClusterConfig
    (retrieves kubeconfig from Secret)
         ↓
K8sClientBuilder.BuildDynamicClient
    (creates K8s client for seed cluster)
         ↓
CAPIApplierService.ApplyCAPIResources
    (applies CRDs to seed cluster)
         ↓
    Return cluster
```

## Security Considerations

1. **Secret Access**: The application requires read access to kubeconfig Secrets. Use RBAC to limit access.

2. **Kubeconfig Permissions**: Ensure kubeconfigs in Secrets have minimal required permissions on seed clusters.

3. **Network Access**: The runtime cluster must have network access to seed cluster API servers.

4. **TLS Verification**: Kubeconfigs should use TLS certificates for secure communication.

## Testing Recommendations

### Unit Tests
- Mock K8sClientBuilder for testing ClusterService
- Mock Kubernetes client for testing CAPIApplierService
- Test error handling paths

### Integration Tests
- Test end-to-end cluster creation with actual Kubernetes clusters
- Verify CAPI resources are correctly applied
- Test Secret retrieval and kubeconfig parsing

### Local Development
- Use a local Kubernetes cluster (kind, minikube, etc.) and deploy infracore inside it
- Configure `kubernetes.seedNamespaceTemplate` to match the namespace pattern containing seed kubeconfig Secrets (for example, `seed-cluster-%s`)
- Validate database and API interactions while CAPI resources are applied via the local cluster

## Future Enhancements

The implementation is designed to support future enhancements:

1. **Resource Templates**: Pre-defined CAPI templates for different providers
2. **Status Monitoring**: Watch CAPI resources and update cluster status
3. **Seed Provisioning**: Automate seed cluster creation and Secret generation
4. **Multi-Provider Support**: AWS, GCP, Azure, etc.
5. **Custom Resources**: Allow users to customize CAPI manifests via API
6. **Rollback Logic**: Automatic cleanup on failures
7. **Resource Validation**: Schema validation before applying

## References

- See `/docs/CAPI_INTEGRATION.md` for detailed usage guide
- Cluster API: https://cluster-api.sigs.k8s.io/
- Client-Go: https://github.com/kubernetes/client-go
