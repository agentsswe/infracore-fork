package service

import (
	"context"
	"errors"
	"testing"

	"github.com/infradohq/infracore/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"
)

type mockScalingPolicyRepo struct {
	mock.Mock
}

func (m *mockScalingPolicyRepo) Create(ctx context.Context, policy *domain.ScalingPolicy) error {
	args := m.Called(ctx, policy)
	if args.Get(0) != nil {
		return args.Error(0)
	}

	return nil
}

func (m *mockScalingPolicyRepo) FindByUUID(ctx context.Context, uuid string) (*domain.ScalingPolicy, error) {
	args := m.Called(ctx, uuid)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}

	return args.Get(0).(*domain.ScalingPolicy), args.Error(1)
}

func (m *mockScalingPolicyRepo) Update(ctx context.Context, policy *domain.ScalingPolicy) error {
	args := m.Called(ctx, policy)
	if args.Get(0) != nil {
		return args.Error(0)
	}

	return nil
}

func (m *mockScalingPolicyRepo) Delete(ctx context.Context, uuid string) error {
	args := m.Called(ctx, uuid)
	if args.Get(0) != nil {
		return args.Error(0)
	}

	return nil
}

func (m *mockScalingPolicyRepo) ListByWorkspaceUUID(ctx context.Context, workspaceUUID string) ([]domain.ScalingPolicy, error) {
	args := m.Called(ctx, workspaceUUID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}

	return args.Get(0).([]domain.ScalingPolicy), args.Error(1)
}

func newMockScalingPolicyRepo() *mockScalingPolicyRepo {
	return &mockScalingPolicyRepo{}
}

func newTestScalingPolicy() *domain.ScalingPolicy {
	return &domain.ScalingPolicy{
		Name:            "test-policy",
		Description:     "Test scaling policy",
		WorkspaceUUID:   "550e8400-e29b-41d4-a716-446655440000",
		MetricType:      "cpu",
		Threshold:       75.0,
		ScaleUpStep:     2,
		ScaleDownStep:   1,
		MinReplicas:     1,
		MaxReplicas:     10,
		CooldownSeconds: 300,
		Enabled:         true,
	}
}

func newTestLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

func TestScalingPolicyService_CreatePolicy_Success(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()

	repo.On("Create", mock.Anything, policy).Return(nil)

	created, err := svc.CreatePolicy(context.Background(), policy)
	assert.NoError(t, err)
	assert.Equal(t, policy.Name, created.Name)
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_CreatePolicy_Validation_MaxReplicasLessThanMinReplicas(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.MaxReplicas = 0 // less than MinReplicas (1)

	_, err := svc.CreatePolicy(context.Background(), policy)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "max_replicas")
}

func TestScalingPolicyService_CreatePolicy_Validation_EqualReplicas(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.MaxReplicas = 1 // equal to MinReplicas

	_, err := svc.CreatePolicy(context.Background(), policy)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "max_replicas")
}

func TestScalingPolicyService_CreatePolicy_Validation_NegativeScaleUpStep(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.ScaleUpStep = -1

	_, err := svc.CreatePolicy(context.Background(), policy)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "scale_up_step")
}

func TestScalingPolicyService_CreatePolicy_Validation_NegativeScaleDownStep(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.ScaleDownStep = -1

	_, err := svc.CreatePolicy(context.Background(), policy)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "scale_down_step")
}

func TestScalingPolicyService_CreatePolicy_Validation_NegativeCooldown(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.CooldownSeconds = -1

	_, err := svc.CreatePolicy(context.Background(), policy)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cooldown_seconds")
}

func TestScalingPolicyService_GetPolicy_Success(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.UUID = "550e8400-e29b-41d4-a716-446655440001"

	repo.On("FindByUUID", mock.Anything, policy.UUID).Return(policy, nil)

	found, err := svc.GetPolicy(context.Background(), policy.UUID)
	assert.NoError(t, err)
	assert.Equal(t, policy.UUID, found.UUID)
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_GetPolicy_NotFound(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	uuid := "550e8400-e29b-41d4-a716-446655440001"

	repo.On("FindByUUID", mock.Anything, uuid).Return(nil, domain.ErrScalingPolicyNotFound)

	_, err := svc.GetPolicy(context.Background(), uuid)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrScalingPolicyNotFound))
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_UpdatePolicy_Success(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.UUID = "550e8400-e29b-41d4-a716-446655440001"

	repo.On("Update", mock.Anything, policy).Return(nil)

	updated, err := svc.UpdatePolicy(context.Background(), policy)
	assert.NoError(t, err)
	assert.Equal(t, policy.UUID, updated.UUID)
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_UpdatePolicy_ValidationFails(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.MaxReplicas = 0

	_, err := svc.UpdatePolicy(context.Background(), policy)
	assert.Error(t, err)
}

func TestScalingPolicyService_DeletePolicy_Success(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	uuid := "550e8400-e29b-41d4-a716-446655440001"

	repo.On("Delete", mock.Anything, uuid).Return(nil)

	err := svc.DeletePolicy(context.Background(), uuid)
	assert.NoError(t, err)
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_DeletePolicy_NotFound(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	uuid := "550e8400-e29b-41d4-a716-446655440001"

	repo.On("Delete", mock.Anything, uuid).Return(domain.ErrScalingPolicyNotFound)

	err := svc.DeletePolicy(context.Background(), uuid)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrScalingPolicyNotFound))
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_ListPoliciesByWorkspace_Success(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	workspaceUUID := "550e8400-e29b-41d4-a716-446655440000"
	policies := []domain.ScalingPolicy{*newTestScalingPolicy()}

	repo.On("ListByWorkspaceUUID", mock.Anything, workspaceUUID).Return(policies, nil)

	result, err := svc.ListPoliciesByWorkspace(context.Background(), workspaceUUID)
	assert.NoError(t, err)
	assert.Len(t, result, 1)
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_EvaluatePolicy_ScaleUp(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.UUID = "550e8400-e29b-41d4-a716-446655440001"

	repo.On("FindByUUID", mock.Anything, policy.UUID).Return(policy, nil)

	result, err := svc.EvaluatePolicy(context.Background(), policy.UUID, 80.0)
	assert.NoError(t, err)
	assert.Equal(t, "scale_up", result.Action)
	assert.Equal(t, 3, result.Recommended) // min + scale_up_step
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_EvaluatePolicy_ScaleDown(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.UUID = "550e8400-e29b-41d4-a716-446655440001"
	policy.Threshold = 50.0

	repo.On("FindByUUID", mock.Anything, policy.UUID).Return(policy, nil)

	result, err := svc.EvaluatePolicy(context.Background(), policy.UUID, 30.0)
	assert.NoError(t, err)
	assert.Equal(t, "scale_down", result.Action)
	assert.Equal(t, 9, result.Recommended) // max - scale_down_step
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_EvaluatePolicy_NoChange(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.UUID = "550e8400-e29b-41d4-a716-446655440001"
	policy.Threshold = 75.0

	repo.On("FindByUUID", mock.Anything, policy.UUID).Return(policy, nil)

	result, err := svc.EvaluatePolicy(context.Background(), policy.UUID, 75.0)
	assert.NoError(t, err)
	assert.Equal(t, "no_change", result.Action)
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_EvaluatePolicy_Disabled(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	policy := newTestScalingPolicy()
	policy.UUID = "550e8400-e29b-41d4-a716-446655440001"
	policy.Enabled = false

	repo.On("FindByUUID", mock.Anything, policy.UUID).Return(policy, nil)

	result, err := svc.EvaluatePolicy(context.Background(), policy.UUID, 80.0)
	assert.NoError(t, err)
	assert.Equal(t, "no_change", result.Action)
	assert.Equal(t, "policy is disabled", result.Reason)
	repo.AssertExpectations(t)
}

func TestScalingPolicyService_EvaluatePolicy_NotFound(t *testing.T) {
	repo := newMockScalingPolicyRepo()
	svc := NewScalingPolicyService(repo, newTestLogger())
	uuid := "550e8400-e29b-41d4-a716-446655440001"

	repo.On("FindByUUID", mock.Anything, uuid).Return(nil, domain.ErrScalingPolicyNotFound)

	_, err := svc.EvaluatePolicy(context.Background(), uuid, 80.0)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrScalingPolicyNotFound))
	repo.AssertExpectations(t)
}
