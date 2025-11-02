package service

import (
	"context"

	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

type PlanService struct {
	planRepo domain.ClusterPlanRepository
	logger   *zap.Logger
}

func NewPlanService(planRepo domain.ClusterPlanRepository, logger *zap.Logger) *PlanService {
	return &PlanService{
		planRepo: planRepo,
		logger:   logger,
	}
}

func (s *PlanService) ListPlans(ctx context.Context, limit, offset int) ([]*domain.ClusterPlan, error) {
	s.logger.Debug("Listing cluster plans", zap.Int("limit", limit), zap.Int("offset", offset))

	plans, err := s.planRepo.List(ctx, limit, offset)
	if err != nil {
		s.logger.Error("Failed to list cluster plans", zap.Error(err))

		return nil, err
	}

	s.logger.Info("Cluster plans listed successfully", zap.Int("count", len(plans)))

	return plans, nil
}

