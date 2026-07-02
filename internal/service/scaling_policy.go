package service

import (
	"context"
	"fmt"

	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

type ScalingPolicyService struct {
	scalingPolicyRepo domain.ScalingPolicyRepository
	logger            *zap.Logger
}

func NewScalingPolicyService(scalingPolicyRepo domain.ScalingPolicyRepository, logger *zap.Logger) *ScalingPolicyService {
	return &ScalingPolicyService{
		scalingPolicyRepo: scalingPolicyRepo,
		logger:            logger,
	}
}

// PolicyEvaluationResult holds the outcome of evaluating a scaling policy.
type PolicyEvaluationResult = domain.ScalingPolicyEvaluationResult

func (s *ScalingPolicyService) CreatePolicy(ctx context.Context, policy *domain.ScalingPolicy) (*domain.ScalingPolicy, error) {
	s.logger.Debug("Creating scaling policy",
		zap.String("name", policy.Name),
		zap.String("workspace_uuid", policy.WorkspaceUUID))

	if err := validateScalingPolicy(policy); err != nil {
		s.logger.Warn("Scaling policy validation failed",
			zap.String("name", policy.Name),
			zap.Error(err))

		return nil, err
	}

	err := s.scalingPolicyRepo.Create(ctx, policy)
	if err != nil {
		s.logger.Error("Failed to create scaling policy",
			zap.String("name", policy.Name),
			zap.Error(err))

		return nil, err
	}

	s.logger.Info("Scaling policy created successfully",
		zap.String("uuid", policy.UUID),
		zap.String("name", policy.Name))

	return policy, nil
}

func (s *ScalingPolicyService) GetPolicy(ctx context.Context, uuid string) (*domain.ScalingPolicy, error) {
	s.logger.Debug("Getting scaling policy", zap.String("uuid", uuid))

	policy, err := s.scalingPolicyRepo.FindByUUID(ctx, uuid)
	if err != nil {
		s.logger.Error("Failed to get scaling policy",
			zap.String("uuid", uuid),
			zap.Error(err))

		return nil, err
	}

	s.logger.Info("Scaling policy retrieved successfully",
		zap.String("uuid", policy.UUID),
		zap.String("name", policy.Name))

	return policy, nil
}

func (s *ScalingPolicyService) UpdatePolicy(ctx context.Context, policy *domain.ScalingPolicy) (*domain.ScalingPolicy, error) {
	s.logger.Debug("Updating scaling policy",
		zap.String("uuid", policy.UUID),
		zap.String("name", policy.Name))

	if err := validateScalingPolicy(policy); err != nil {
		s.logger.Warn("Scaling policy validation failed",
			zap.String("uuid", policy.UUID),
			zap.Error(err))

		return nil, err
	}

	err := s.scalingPolicyRepo.Update(ctx, policy)
	if err != nil {
		s.logger.Error("Failed to update scaling policy",
			zap.String("uuid", policy.UUID),
			zap.Error(err))

		return nil, err
	}

	s.logger.Info("Scaling policy updated successfully",
		zap.String("uuid", policy.UUID),
		zap.String("name", policy.Name))

	return policy, nil
}

func (s *ScalingPolicyService) DeletePolicy(ctx context.Context, uuid string) error {
	s.logger.Debug("Deleting scaling policy", zap.String("uuid", uuid))

	err := s.scalingPolicyRepo.Delete(ctx, uuid)
	if err != nil {
		s.logger.Error("Failed to delete scaling policy",
			zap.String("uuid", uuid),
			zap.Error(err))

		return err
	}

	s.logger.Info("Scaling policy deleted successfully", zap.String("uuid", uuid))

	return nil
}

func (s *ScalingPolicyService) ListPoliciesByWorkspace(ctx context.Context, workspaceUUID string) ([]domain.ScalingPolicy, error) {
	s.logger.Debug("Listing scaling policies by workspace",
		zap.String("workspace_uuid", workspaceUUID))

	policies, err := s.scalingPolicyRepo.ListByWorkspaceUUID(ctx, workspaceUUID)
	if err != nil {
		s.logger.Error("Failed to list scaling policies by workspace",
			zap.String("workspace_uuid", workspaceUUID),
			zap.Error(err))

		return nil, err
	}

	s.logger.Info("Scaling policies listed successfully",
		zap.String("workspace_uuid", workspaceUUID),
		zap.Int("count", len(policies)))

	return policies, nil
}

func (s *ScalingPolicyService) EvaluatePolicy(ctx context.Context, uuid string, currentMetric float64) (*PolicyEvaluationResult, error) {
	s.logger.Debug("Evaluating scaling policy",
		zap.String("uuid", uuid),
		zap.Float64("current_metric", currentMetric))

	policy, err := s.scalingPolicyRepo.FindByUUID(ctx, uuid)
	if err != nil {
		s.logger.Error("Failed to find scaling policy for evaluation",
			zap.String("uuid", uuid),
			zap.Error(err))

		return nil, err
	}

	if !policy.Enabled {
		s.logger.Info("Scaling policy is disabled, no action taken",
			zap.String("uuid", uuid))

		return &PolicyEvaluationResult{
			Action:      "no_change",
			Recommended: policy.MinReplicas,
			Reason:      "policy is disabled",
		}, nil
	}

	var result PolicyEvaluationResult

	if currentMetric > policy.Threshold {
		recommended := policy.MinReplicas + policy.ScaleUpStep
		if recommended > policy.MaxReplicas {
			recommended = policy.MaxReplicas
		}

		result = PolicyEvaluationResult{
			Action:      "scale_up",
			Recommended: recommended,
			Reason:      fmt.Sprintf("metric %.2f exceeds threshold %.2f", currentMetric, policy.Threshold),
		}
	} else if currentMetric < policy.Threshold {
		recommended := policy.MaxReplicas - policy.ScaleDownStep
		if recommended < policy.MinReplicas {
			recommended = policy.MinReplicas
		}

		result = PolicyEvaluationResult{
			Action:      "scale_down",
			Recommended: recommended,
			Reason:      fmt.Sprintf("metric %.2f below threshold %.2f", currentMetric, policy.Threshold),
		}
	} else {
		result = PolicyEvaluationResult{
			Action:      "no_change",
			Recommended: policy.MinReplicas,
			Reason:      fmt.Sprintf("metric %.2f at threshold %.2f", currentMetric, policy.Threshold),
		}
	}

	s.logger.Info("Scaling policy evaluated",
		zap.String("uuid", uuid),
		zap.String("action", result.Action),
		zap.Int("recommended", result.Recommended),
		zap.String("reason", result.Reason))

	return &result, nil
}

func validateScalingPolicy(policy *domain.ScalingPolicy) error {
	if policy.MaxReplicas <= policy.MinReplicas {
		return fmt.Errorf("max_replicas (%d) must be greater than min_replicas (%d)", policy.MaxReplicas, policy.MinReplicas)
	}

	if policy.ScaleUpStep < 0 {
		return fmt.Errorf("scale_up_step must be non-negative")
	}

	if policy.ScaleDownStep < 0 {
		return fmt.Errorf("scale_down_step must be non-negative")
	}

	if policy.CooldownSeconds < 0 {
		return fmt.Errorf("cooldown_seconds must be non-negative")
	}

	return nil
}
