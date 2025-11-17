package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/api/resource"
)

type Config struct {
	Server struct {
		Addr string
	}
	CORS struct {
		AllowOrigins []string
	}
	DB struct {
		DSN string
	}
	JWT struct {
		Secret        string
		Expiry        time.Duration
		RefreshExpiry time.Duration
	}
	Kubernetes struct {
		// SeedNamespaceTemplate renders the namespace where seed cluster kubeconfig Secrets live.
		// Use `%s` as placeholder for the seed cluster slug (e.g. "seed-cluster-%s").
		SeedNamespaceTemplate string
		Workload              struct {
			// DomainTemplate renders the cluster control plane hostname.
			// Use two `%s` placeholders: first for seed cluster slug, second for region slug.
			// Example: "cluster.%s.seed.%s.infrado.cloud"
			DomainTemplate          string `mapstructure:"domain_suffix"`
			ServiceCIDR             string `mapstructure:"service_cidr"`
			APIIngressPort          int    `mapstructure:"api_ingress_port"`
			KonnectivityIngressPort int    `mapstructure:"konnectivity_ingress_port"`
			Headscale               struct {
				Version        string            `mapstructure:"version"`
				StorageSize    string            `mapstructure:"storage_size"`
				StorageSizeQty resource.Quantity // Parsed from StorageSize
				// DomainTemplate renders the Headscale VPN hostname.
				// Use two `%s` placeholders: first for seed cluster slug, second for region slug.
				// Example: "vpn.%s.seed.%s.infrado.cloud"
				DomainTemplate     string   `mapstructure:"domain_suffix"`
				APIKeyManagerImage string   `mapstructure:"api_key_manager_image"`
				TLSStoreName       string   `mapstructure:"tls_store_name"`
				TLSStoreNamespace  string   `mapstructure:"tls_store_namespace"`
				ImagePullSecrets   []string `mapstructure:"image_pull_secrets"`
			}
		}
	}
	Cluster struct {
		AllowedNodeCIDRs []string `mapstructure:"allowed_node_cidrs"`
	}
}

func Load() (*Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AutomaticEnv()
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	err := viper.ReadInConfig()
	if err != nil {
		return nil, err
	}

	var cfg Config

	err = viper.Unmarshal(&cfg)
	if err != nil {
		return nil, err
	}

	// Parse storage size to Quantity
	cfg.Kubernetes.Workload.Headscale.StorageSizeQty, err = resource.ParseQuantity(cfg.Kubernetes.Workload.Headscale.StorageSize)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Headscale storage size: %w", err)
	}

	return &cfg, nil
}
