# Apply test data to PostgreSQL
resource "null_resource" "apply_test_data" {
  depends_on = [null_resource.wait_for_infracore_deployment]

  provisioner "local-exec" {
    command     = <<-EOT
      #!/bin/bash
      set -e
      
      export KUBECONFIG=${path.module}/out/infracore-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.infracore.kubeconfig[0].config_file}' > $KUBECONFIG
      
      # Port forward to PostgreSQL
      kubectl -n ${kubernetes_namespace.infracore.metadata[0].name} port-forward svc/infracore-postgresql 5432:5432 &
      PF_PID=$!
      
      # Wait for port-forward to establish
      sleep 5
      
      # Apply test SQL
      PGPASSWORD=${var.postgres_password} psql -h localhost -U ${var.postgres_user} -d ${var.postgres_database} -f ${path.module}/../test.sql
      
      # Kill port-forward
      kill $PF_PID 2>/dev/null || true
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}

# Create test user
resource "null_resource" "create_test_user" {
  depends_on = [null_resource.apply_test_data]

  provisioner "local-exec" {
    command     = <<-EOT
      #!/bin/bash
      set -e
      
      export KUBECONFIG=${path.module}/out/infracore-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.infracore.kubeconfig[0].config_file}' > $KUBECONFIG
      
      # Port forward to infracore service
      kubectl -n ${kubernetes_namespace.infracore.metadata[0].name} port-forward svc/infracore 8080:8080 &
      PF_PID=$!
      
      # Wait for port-forward to establish
      sleep 5
      
      # Create user
      curl -X POST -H "Host: us-east-1.api.infrado.com" \
        "http://localhost:8080/v1/signup" \
        -H "Content-Type: application/json" \
        -d '{
          "email":"${var.test_user_email}",
          "password":"${var.test_user_password}",
          "first_name":"Test",
          "last_name":"User"
        }' || true
      
      # Login and get token
      echo ""
      echo "=== Login Response ==="
      curl -s -X POST -H "Host: us-east-1.api.infrado.com" \
        "http://localhost:8080/v1/login" \
        -H "Content-Type: application/json" \
        -d '{
          "email":"${var.test_user_email}",
          "password":"${var.test_user_password}"
        }' | jq
      
      # Kill port-forward
      kill $PF_PID 2>/dev/null || true
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}
