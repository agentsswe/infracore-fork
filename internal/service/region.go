package service

import (
	"context"

	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

type RegionService struct {
	regionRepo domain.RegionRepository
	logger     *zap.Logger
}

func NewRegionService(regionRepo domain.RegionRepository, logger *zap.Logger) *RegionService {
	return &RegionService{
		regionRepo: regionRepo,
		logger:     logger,
	}
}

func (s *RegionService) ListRegions(ctx context.Context, limit, offset int, enabled *bool) ([]*domain.Region, error) {
	s.logger.Debug("Listing regions",
		zap.Int("limit", limit),
		zap.Int("offset", offset),
		zap.Any("enabled", enabled))

	regions, err := s.regionRepo.List(ctx, limit, offset, enabled)
	if err != nil {
		s.logger.Error("Failed to list regions",
			zap.Int("limit", limit),
			zap.Int("offset", offset),
			zap.Error(err))

		return nil, err
	}

	s.logger.Info("Regions listed successfully",
		zap.Int("count", len(regions)))

	return regions, nil
}
