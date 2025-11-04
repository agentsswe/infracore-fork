package config

import (
	"strings"
	"time"

	"github.com/spf13/viper"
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
			DomainSuffix            string `mapstructure:"domain_suffix"`
			ServiceCIDR             string `mapstructure:"service_cidr"`
			APIIngressPort          int    `mapstructure:"api_ingress_port"`
			KonnectivityIngressPort int    `mapstructure:"konnectivity_ingress_port"`
		}
	}
	Netmaker struct {
		Host     string
		BasePath string
		Scheme   string
		Token    string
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

	return &cfg, nil
}
