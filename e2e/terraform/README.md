# InfraDo E2E Testing with Terraform and Scaleway

This Terraform configuration sets up the complete E2E testing environment for InfraDo using Scaleway Kubernetes clusters.

## Prerequisites

1. **Scaleway Account**
   - Create account at <https://console.scaleway.com>
   - Generate API credentials (Access Key and Secret Key)

2. **Required Tools**
   - Terraform >= 1.0
   - kubectl
   - helm
   - psql (PostgreSQL client)
   - jq

3. **Environment Variables**
   ```bash
   export SCW_ACCESS_KEY="your-access-key"
   export SCW_SECRET_KEY="your-secret-key"
   export SCW_DEFAULT_ORGANIZATION_ID="your-organization-id"
   export SCW_DEFAULT_PROJECT_ID="your-project-id"
   ```

## Quick Start

```bash
# 0. Helm dependency update
cd deployments/charts/infracore && helm dependency update

# 1. Initialize Terraform
terraform init

# 2. Deploy
terraform apply

# 3. Use clusters
export KUBECONFIG=../out/infracore-kubeconfig.yaml
kubectl get pods -n infracore

# 4. Destroy (IMPORTANT!)
terraform destroy
```
