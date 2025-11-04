package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	httptransport "github.com/go-openapi/runtime/client"
	"github.com/go-openapi/strfmt"
	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/infradohq/infracore/pkg/netmaker/client"
	"github.com/infradohq/infracore/pkg/netmaker/client/networks"
	"github.com/infradohq/infracore/pkg/netmaker/models"
	"go.uber.org/zap"
)

var (
	errNetmakerHostRequired    = errors.New("netmaker host is required")
	errNetmakerTokenRequired   = errors.New("netmaker token is required")
	errClusterNil              = errors.New("cluster cannot be nil")
	errClusterNodeCIDRRequired = errors.New("cluster node CIDR is required")
)

// NetmakerService handles Netmaker network lifecycle operations.
type NetmakerService struct {
	client *client.Netmaker
	logger *zap.Logger
}

// NewNetmakerService creates a new NetmakerService with the provided configuration.
func NewNetmakerService(cfg *config.Config, logger *zap.Logger) (*NetmakerService, error) {
	if cfg.Netmaker.Host == "" {
		return nil, errNetmakerHostRequired
	}

	if cfg.Netmaker.Token == "" {
		return nil, errNetmakerTokenRequired
	}

	// Create transport config with custom settings
	transportCfg := client.DefaultTransportConfig().
		WithHost(cfg.Netmaker.Host).
		WithBasePath(cfg.Netmaker.BasePath).
		WithSchemes([]string{cfg.Netmaker.Scheme})

	// Create authenticated transport
	transport := httptransport.New(transportCfg.Host, transportCfg.BasePath, transportCfg.Schemes)
	transport.DefaultAuthentication = httptransport.BearerToken(cfg.Netmaker.Token)

	netmakerClient := client.New(transport, strfmt.Default)

	return &NetmakerService{
		client: netmakerClient,
		logger: logger,
	}, nil
}

// CreateNetwork creates a Netmaker network for the given cluster.
// The network uses the cluster's NodeCIDR as the address range.
func (s *NetmakerService) CreateNetwork(ctx context.Context, cluster *domain.Cluster) error {
	if cluster == nil {
		return errClusterNil
	}

	if cluster.NodeCIDR == "" {
		return errClusterNodeCIDRRequired
	}

	// Generate a unique network ID based on cluster UUID
	// Netmaker network IDs must be 1-32 characters
	// Remove hyphens from UUID to fit within limit (36 chars -> 32 chars)
	networkID := strings.ReplaceAll(cluster.UUID.String(), "-", "")

	// Build the network request
	network := &models.ModelsNetwork{
		Netid:        &networkID,
		Addressrange: cluster.NodeCIDR,
		Isipv4:       "yes",
		Defaultacl:   "yes", // Allow all by default
	}

	// Create the network
	params := networks.NewPostAPINetworksParamsWithContext(ctx)
	params.SetBody(network)

	_, err := s.client.Networks.PostAPINetworks(params, nil)
	if err != nil {
		s.logger.Error("Failed to create Netmaker network",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("network_id", networkID),
			zap.String("cidr", cluster.NodeCIDR),
			zap.Error(err))

		return fmt.Errorf("failed to create netmaker network: %w", err)
	}

	s.logger.Info("Successfully created Netmaker network",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("network_id", networkID),
		zap.String("cidr", cluster.NodeCIDR))

	return nil
}

// DeleteNetwork deletes a Netmaker network for the given cluster.
func (s *NetmakerService) DeleteNetwork(ctx context.Context, cluster *domain.Cluster) error {
	if cluster == nil {
		return errClusterNil
	}

	// Generate the same network ID as CreateNetwork
	// Remove hyphens from UUID to fit within Netmaker's 32-char limit
	networkID := strings.ReplaceAll(cluster.UUID.String(), "-", "")

	params := networks.NewDeleteAPINetworksNetworknameParamsWithContext(ctx)
	params.SetNetworkname(networkID)

	_, err := s.client.Networks.DeleteAPINetworksNetworkname(params, nil)
	if err != nil {
		s.logger.Error("Failed to delete Netmaker network",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("network_id", networkID),
			zap.Error(err))

		return fmt.Errorf("failed to delete netmaker network: %w", err)
	}

	s.logger.Info("Successfully deleted Netmaker network",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("network_id", networkID))

	return nil
}
