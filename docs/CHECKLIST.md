# CAPI Integration Implementation Checklist

## ✅ Completed (by this implementation)

- [x] Add Kubernetes client dependencies (k8s.io/client-go, etc.)
- [x] Implement `K8sClientBuilder` service
- [x] Implement `CAPIApplierService` 
- [x] Add K0smotron workload composer for control plane manifests
- [x] Update `ClusterService` to support typed CAPI operations
- [x] Add Kubernetes configuration to config.yaml
- [x] Update main.go to initialize CAPI services
- [x] Add graceful fallback when not running in-cluster
- [x] Create comprehensive documentation
- [x] Create example CAPI resource generation code

## 🚧 Next Steps (for you to implement)

### 1. Extend Workload Composer (optional)

**File**: `/internal/service/workload/composer.go`

**What to do**:
- Introduce provider-specific infrastructure objects if you need more than the default `RemoteCluster`
- Emit additional resources (machine deployments, ingress variations) when required
- Parameterise the Traefik entry points or service names if your environment differs

### 2. Create Kubeconfig Secrets

**What to do**:
Create a Secret for each seed cluster containing its kubeconfig.

**Secret naming**: `<seed-cluster-slug>-kubeconfig`

**Example**:
```bash
# Get kubeconfig from seed cluster
kubectl --kubeconfig=seed-cluster.kubeconfig config view --flatten --minify > kubeconfig.yaml

# Create Secret
kubectl create secret generic my-seed-kubeconfig \
  --from-file=kubeconfig=kubeconfig.yaml \
  --namespace=default  # or your configured namespace
```

**Alternative** (for multiple seeds):
```bash
# Script to create secrets for all seeds
#!/bin/bash
SEEDS=("us-west-seed-1" "us-east-seed-1" "eu-west-seed-1")

for seed in "${SEEDS[@]}"; do
  kubectl create secret generic ${seed}-kubeconfig \
    --from-file=kubeconfig=./kubeconfigs/${seed}.yaml \
    --namespace=infracore-system
done
```

### 3. Configure RBAC Permissions

**File**: Create `/deployments/kubernetes/rbac.yaml`

**What to do**:
```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: infracore
  namespace: infracore-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: infracore-secret-reader
  namespace: infracore-system
rules:
- apiGroups: [""]
  resources: ["secrets"]
  verbs: ["get", "list"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: infracore-secret-reader
  namespace: infracore-system
subjects:
- kind: ServiceAccount
  name: infracore
  namespace: infracore-system
roleRef:
  kind: Role
  name: infracore-secret-reader
  apiGroup: rbac.authorization.k8s.io
```

**Apply**:
```bash
kubectl apply -f deployments/kubernetes/rbac.yaml
```

### 4. Update Kubernetes Deployment

**File**: Update `/deployments/charts/infracore/values.yaml`

**What to do**:
Add service account configuration:
```yaml
serviceAccount:
  create: true
  name: infracore
  annotations: {}

kubernetes:
  seedNamespaceTemplate: seed-cluster-%s
```

**File**: Update `/deployments/charts/infracore/templates/deployment.yaml`

Add to spec.template.spec:
```yaml
spec:
  template:
    spec:
      serviceAccountName: {{ .Values.serviceAccount.name }}
      # ... rest of your deployment spec
```

### 5. Update Application Config

**File**: Update your production `config.yaml` or environment variables

**For in-cluster deployment**:
```yaml
kubernetes:
  seedNamespaceTemplate: "seed-cluster-%s"
```

**For local development using kind/minikube**:
- Deploy infracore inside the local cluster.
- Ensure `kubernetes.seedNamespaceTemplate` matches the namespace pattern containing the kubeconfig Secrets.

### 6. Testing Checklist

#### Integration Testing
- [ ] Deploy application to Kubernetes cluster
- [ ] Create kubeconfig Secrets for seed clusters
- [ ] Apply RBAC manifests
- [ ] Create a test cluster via API
- [ ] Verify CAPI resources appear on seed cluster:
  ```bash
  kubectl --kubeconfig=/path/to/seed-kubeconfig get clusters
  kubectl --kubeconfig=/path/to/seed-kubeconfig get k0smotroncontrolplanes.controlplane.cluster.x-k8s.io
  kubectl --kubeconfig=/path/to/seed-kubeconfig get remoteclusters.infrastructure.cluster.x-k8s.io
  kubectl --kubeconfig=/path/to/seed-kubeconfig get ingressroutetcps.traefik.io -n <cluster-namespace>
  ```
- [ ] Check application logs for successful CAPI resource application
- [ ] Test error scenarios (missing Secret, invalid kubeconfig, etc.)

### 7. Monitoring and Observability

**What to do**:
- Add metrics for CAPI operations (success/failure counts)
- Create dashboards to monitor cluster creation
- Set up alerts for CAPI application failures
- Consider adding distributed tracing

**Example metrics to add**:
```go
// In internal/service/capi_applier.go
var (
    capiResourcesApplied = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "infracore_capi_resources_applied_total",
            Help: "Total number of CAPI resources applied",
        },
        []string{"seed_cluster", "resource_kind"},
    )
    
    capiResourceApplyErrors = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "infracore_capi_resource_apply_errors_total",
            Help: "Total number of CAPI resource application errors",
        },
        []string{"seed_cluster", "resource_kind", "error_type"},
    )
)
```

### 8. Documentation Updates

- [ ] Update main README.md with CAPI integration overview
- [ ] Document your specific CAPI resource structure
- [ ] Create runbook for troubleshooting common issues
- [ ] Document seed cluster setup process
- [ ] Add architecture diagrams

### 9. Future Enhancements to Consider

- [ ] Template-based CAPI resource generation
- [ ] Multi-provider support (AWS, GCP, Azure)
- [ ] CAPI resource status monitoring and reconciliation
- [ ] Automatic seed cluster provisioning
- [ ] Custom resource validation
- [ ] Rollback mechanisms for failed deployments
- [ ] API endpoints for CAPI resource customization
- [ ] Support for cluster upgrades
- [ ] Support for cluster scaling

## Quick Reference

### Important Files

| File | Purpose |
|------|---------|
| `internal/service/cluster.go` | Main cluster service - modify `CreateCluster()` |
| `internal/service/capi_applier.go` | CAPI resource application logic |
| `internal/service/k8s_client.go` | Kubernetes client builder |
| `internal/domain/capi.go` | CAPI domain models |
| `config.yaml` | Application configuration |
| `docs/CAPI_INTEGRATION.md` | Detailed integration guide |
| `docs/IMPLEMENTATION_SUMMARY.md` | Implementation overview |

### Key Concepts

- **Seed Cluster**: Existing Kubernetes cluster that hosts workload clusters
- **Workload Cluster**: CAPI-managed cluster created by infracore
- **Kubeconfig Secret**: Contains authentication info for seed cluster
- **Server-Side Apply**: Kubernetes operation used to apply resources

### Common Commands

```bash
# Build
go build ./...

# Run locally (no K8s integration)
./bin/infracore

# Check logs for CAPI operations
kubectl logs -f deployment/infracore -n infracore-system | grep -i capi

# View CAPI resources on seed
kubectl --kubeconfig=seed.kubeconfig get clusters,kubeadmcontrolplanes,machinedeployments

# Debug kubeconfig Secret
kubectl get secret my-seed-kubeconfig -n infracore-system -o yaml
kubectl get secret my-seed-kubeconfig -n infracore-system -o jsonpath='{.data.kubeconfig}' | base64 -d
```

## Need Help?

Refer to:
- `/docs/CAPI_INTEGRATION.md` - Comprehensive integration guide
- `/docs/IMPLEMENTATION_SUMMARY.md` - What was implemented
- `/internal/service/workload/composer.go` - K0smotron workload composer
- [Cluster API Documentation](https://cluster-api.sigs.k8s.io/)
