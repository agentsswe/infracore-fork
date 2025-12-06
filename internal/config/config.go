package config

import (
	"fmt"
	"net"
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
		DSN      string
		Host     string
		Port     string
		User     string
		Password string
		Database string
		SSLMode  string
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
			DomainTemplate string `mapstructure:"domain_suffix"`
			Headscale      struct {
				Version        string            `mapstructure:"version"`
				StorageSize    string            `mapstructure:"storage_size"`
				StorageSizeQty resource.Quantity // Parsed from StorageSize
				// DomainTemplate renders the Headscale VPN hostname.
				// Use two `%s` placeholders: first for seed cluster slug, second for region slug.
				// Example: "vpn.%s.seed.%s.infrado.cloud"
				DomainTemplate     string `mapstructure:"domain_suffix"`
				APIKeyManagerImage string `mapstructure:"apikey_manager_image"`
				TLSStoreName       string `mapstructure:"tls_store_name"`
				TLSStoreNamespace  string `mapstructure:"tls_store_namespace"`
			}
		}
	}
	Cluster struct {
		AllowedCIDRs []string `mapstructure:"allowed_cidrs"`
	} `mapstructure:"cluster"`
	StatusSyncer struct {
		Enabled             bool          `mapstructure:"enabled"`
		SyncInterval        time.Duration `mapstructure:"sync_interval"`
		LockRefreshInterval time.Duration `mapstructure:"lock_refresh_interval"`
		BatchSize           int           `mapstructure:"batch_size"`
		MaxConcurrency      int           `mapstructure:"max_concurrency"`
	} `mapstructure:"status_syncer"`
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

	// If DSN is not set but individual DB fields are, construct DSN
	if cfg.DB.DSN == "" && cfg.DB.Host != "" {
		sslMode := cfg.DB.SSLMode
		if sslMode == "" {
			sslMode = "disable"
		}

		hostPort := net.JoinHostPort(cfg.DB.Host, cfg.DB.Port)
		cfg.DB.DSN = fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=%s",
			cfg.DB.User,
			cfg.DB.Password,
			hostPort,
			cfg.DB.Database,
			sslMode,
		)
	}

	return &cfg, nil
}
