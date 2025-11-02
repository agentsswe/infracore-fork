package service

import (
	"context"

	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

type ClusterVersionService struct {
	versionRepo domain.ClusterVersionRepository
	logger      *zap.Logger
}

func NewClusterVersionService(versionRepo domain.ClusterVersionRepository, logger *zap.Logger) *ClusterVersionService {
	return &ClusterVersionService{
		versionRepo: versionRepo,
		logger:      logger,
	}
}

func (s *ClusterVersionService) ListVersions(ctx context.Context, onlyAvailable *bool) ([]*domain.ClusterVersion, error) {
	availableFilter := false
	if onlyAvailable != nil {
		availableFilter = *onlyAvailable
	}

	s.logger.Debug("Listing cluster versions", zap.Bool("only_available", availableFilter))

	versions, err := s.versionRepo.List(ctx, availableFilter)
	if err != nil {
		s.logger.Error("Failed to list cluster versions", zap.Error(err))
		return nil, err
	}

	s.logger.Info("Cluster versions listed successfully", zap.Int("count", len(versions)))

	return versions, nil
}

