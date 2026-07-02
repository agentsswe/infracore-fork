package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/infradohq/infracore/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"
)

type mockScalingPolicyService struct {
	mock.Mock
}

func (m *mockScalingPolicyService) CreatePolicy(ctx context.Context, policy *domain.ScalingPolicy) (*domain.ScalingPolicy, error) {
	args := m.Called(ctx, policy)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.ScalingPolicy), args.Error(1)
}

func (m *mockScalingPolicyService) GetPolicy(ctx context.Context, uuid string) (*domain.ScalingPolicy, error) {
	args := m.Called(ctx, uuid)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.ScalingPolicy), args.Error(1)
}

func (m *mockScalingPolicyService) UpdatePolicy(ctx context.Context, policy *domain.ScalingPolicy) (*domain.ScalingPolicy, error) {
	args := m.Called(ctx, policy)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.ScalingPolicy), args.Error(1)
}

func (m *mockScalingPolicyService) DeletePolicy(ctx context.Context, uuid string) error {
	args := m.Called(ctx, uuid)
	if args.Get(0) != nil {
		return args.Error(0)
	}
	return nil
}

func (m *mockScalingPolicyService) ListPoliciesByWorkspace(ctx context.Context, workspaceUUID string) ([]domain.ScalingPolicy, error) {
	args := m.Called(ctx, workspaceUUID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.ScalingPolicy), args.Error(1)
}

func (m *mockScalingPolicyService) EvaluatePolicy(ctx context.Context, uuid string, currentMetric float64) (*service.PolicyEvaluationResult, error) {
	args := m.Called(ctx, uuid, currentMetric)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*service.PolicyEvaluationResult), args.Error(1)
}

type mockUserRepository struct {
	mock.Mock
}

func (m *mockUserRepository) Create(ctx context.Context, user *domain.User) error {
	args := m.Called(ctx, user)
	if args.Get(0) != nil {
		return args.Error(0)
	}
	return nil
}

func (m *mockUserRepository) FindByUUID(ctx context.Context, uuid uuid.UUID) (*domain.User, error) {
	args := m.Called(ctx, uuid)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}

func (m *mockUserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}

func (m *mockUserRepository) Update(ctx context.Context, user *domain.User) error {
	args := m.Called(ctx, user)
	if args.Get(0) != nil {
		return args.Error(0)
	}
	return nil
}

func (m *mockUserRepository) Delete(ctx context.Context, uuid uuid.UUID) error {
	args := m.Called(ctx, uuid)
	if args.Get(0) != nil {
		return args.Error(0)
	}
	return nil
}

func (m *mockUserRepository) List(ctx context.Context, limit, offset int) ([]*domain.User, error) {
	args := m.Called(ctx, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*domain.User), args.Error(1)
}

func (m *mockUserRepository) ListWorkspaceUUIDs(ctx context.Context, userUUID uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, userUUID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}

func (m *mockUserRepository) CreateRefreshToken(ctx context.Context, token *domain.RefreshToken) error {
	args := m.Called(ctx, token)
	if args.Get(0) != nil {
		return args.Error(0)
	}
	return nil
}

func (m *mockUserRepository) FindRefreshToken(ctx context.Context, token string) (*domain.RefreshToken, error) {
	args := m.Called(ctx, token)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.RefreshToken), args.Error(1)
}

func (m *mockUserRepository) RemoveWorkspace(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error {
	args := m.Called(ctx, userUUID, workspaceUUID)
	if args.Get(0) != nil {
		return args.Error(0)
	}
	return nil
}

func (m *mockUserRepository) GetWorkspacesByUUID(ctx context.Context, uuid uuid.UUID) ([]string, error) {
	args := m.Called(ctx, uuid)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *mockUserRepository) AddWorkspace(ctx context.Context, userUUID uuid.UUID, workspaceUUID uuid.UUID) error {
	args := m.Called(ctx, userUUID, workspaceUUID)
	if args.Get(0) != nil {
		return args.Error(0)
	}
	return nil
}

func (m *mockUserRepository) EnsureWorkspaceMembership(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error {
	args := m.Called(ctx, userUUID, workspaceUUID)
	if args.Get(0) != nil {
		return args.Error(0)
	}
	return nil
}

func newMockScalingPolicySvc() *mockScalingPolicyService {
	return &mockScalingPolicyService{}
}

func newMockUserRepo2() *mockUserRepository {
	return &mockUserRepository{}
}

func newScalingPolicyHandler(svc *mockScalingPolicyService, userRepo *mockUserRepository) *ScalingPolicyHandler {
	logger, _ := zap.NewDevelopment()
	return NewScalingPolicyHandler(svc, userRepo, logger)
}

func TestCreateScalingPolicy(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))

	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	svc.On("CreatePolicy", mock.Anything, mock.Anything).Return(&domain.ScalingPolicy{
		UUID:            "550e8400-e29b-41d4-a716-446655440002",
		Name:            "cpu-policy",
		WorkspaceUUID:   workspaceUUID.String(),
		MetricType:      "cpu",
		Threshold:       75.0,
		ScaleUpStep:     2,
		ScaleDownStep:   1,
		MinReplicas:     1,
		MaxReplicas:     10,
		CooldownSeconds: 300,
		Enabled:         true,
	}, nil)

	body, _ := json.Marshal(map[string]any{
		"name":              "cpu-policy",
		"description":       "Scale on CPU",
		"metric_type":       "cpu",
		"threshold":         75.0,
		"scale_up_step":     2,
		"scale_down_step":   1,
		"min_replicas":      1,
		"max_replicas":      10,
		"cooldown_seconds":  300,
		"enabled":           true,
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/workspaces/"+workspaceUUID.String()+"/scaling-policies", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "workspace_uuid", Value: workspaceUUID.String()}}

	h.CreateScalingPolicy(c)

	assert.Equal(t, http.StatusCreated, w.Code)
	var resp ScalingPolicyResponse
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "cpu-policy", resp.Name)
}

func TestCreateScalingPolicy_InvalidBody(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))
	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	c.Request = httptest.NewRequest(http.MethodPost, "/workspaces/"+workspaceUUID.String()+"/scaling-policies", bytes.NewReader([]byte("{\"bad")))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "workspace_uuid", Value: workspaceUUID.String()}}

	h.CreateScalingPolicy(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreateScalingPolicy_ValidationError(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))
	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	// Validation happens in service, simulate failure
	svc.On("CreatePolicy", mock.Anything, mock.Anything).Return(nil, errors.New("some error"))

	body, _ := json.Marshal(map[string]any{
		"name":              "cpu-policy",
		"metric_type":       "cpu",
		"threshold":         75.0,
		"scale_up_step":     2,
		"scale_down_step":   1,
		"min_replicas":      1,
		"max_replicas":      10,
		"cooldown_seconds":  300,
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/workspaces/"+workspaceUUID.String()+"/scaling-policies", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "workspace_uuid", Value: workspaceUUID.String()}}

	h.CreateScalingPolicy(c)

	// Service returns generic error => internal server error
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestListScalingPolicies(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))
	c.Params = gin.Params{{Key: "workspace_uuid", Value: workspaceUUID.String()}}

	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	svc.On("ListPoliciesByWorkspace", mock.Anything, workspaceUUID.String()).Return([]domain.ScalingPolicy{
		{UUID: "uuid-1", Name: "policy-1"},
	}, nil)
	c.Request = httptest.NewRequest(http.MethodGet, "/workspaces/"+workspaceUUID.String()+"/scaling-policies", nil)

	h.ListScalingPolicies(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp ListScalingPoliciesResponse
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Len(t, resp.Policies, 1)
	assert.Equal(t, "policy-1", resp.Policies[0].Name)
}

func TestGetScalingPolicy(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	policyUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440002")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))
	c.Params = gin.Params{
		{Key: "workspace_uuid", Value: workspaceUUID.String()},
		{Key: "uuid", Value: policyUUID.String()},
	}

	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	svc.On("GetPolicy", mock.Anything, policyUUID.String()).Return(&domain.ScalingPolicy{
		UUID: policyUUID.String(), Name: "policy-1", WorkspaceUUID: workspaceUUID.String(),
	}, nil)
	c.Request = httptest.NewRequest(http.MethodGet, "/workspaces/"+workspaceUUID.String()+"/scaling-policies/"+policyUUID.String(), nil)

	h.GetScalingPolicy(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp ScalingPolicyResponse
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "policy-1", resp.Name)
}

func TestGetScalingPolicy_NotFound(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	policyUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440002")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))
	c.Params = gin.Params{
		{Key: "workspace_uuid", Value: workspaceUUID.String()},
		{Key: "uuid", Value: policyUUID.String()},
	}

	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	svc.On("GetPolicy", mock.Anything, policyUUID.String()).Return(nil, domain.ErrScalingPolicyNotFound)
	c.Request = httptest.NewRequest(http.MethodGet, "/workspaces/"+workspaceUUID.String()+"/scaling-policies/"+policyUUID.String(), nil)

	h.GetScalingPolicy(c)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestUpdateScalingPolicy(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	policyUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440002")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))
	c.Params = gin.Params{
		{Key: "workspace_uuid", Value: workspaceUUID.String()},
		{Key: "uuid", Value: policyUUID.String()},
	}

	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	svc.On("GetPolicy", mock.Anything, policyUUID.String()).Return(&domain.ScalingPolicy{
		UUID: policyUUID.String(), Name: "old-name", WorkspaceUUID: workspaceUUID.String(),
		MinReplicas: 1, MaxReplicas: 10,
	}, nil)
	svc.On("UpdatePolicy", mock.Anything, mock.Anything).Return(&domain.ScalingPolicy{
		UUID: policyUUID.String(), Name: "new-name", WorkspaceUUID: workspaceUUID.String(),
		MinReplicas: 1, MaxReplicas: 10,
	}, nil)

	body, _ := json.Marshal(map[string]any{"name": "new-name"})
	c.Request = httptest.NewRequest(http.MethodPut, "/workspaces/"+workspaceUUID.String()+"/scaling-policies/"+policyUUID.String(), bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	h.UpdateScalingPolicy(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp ScalingPolicyResponse
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "new-name", resp.Name)
}

func TestDeleteScalingPolicy(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	policyUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440002")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))
	c.Params = gin.Params{
		{Key: "workspace_uuid", Value: workspaceUUID.String()},
		{Key: "uuid", Value: policyUUID.String()},
	}

	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	svc.On("DeletePolicy", mock.Anything, policyUUID.String()).Return(nil)
	c.Request = httptest.NewRequest(http.MethodDelete, "/workspaces/"+workspaceUUID.String()+"/scaling-policies/"+policyUUID.String(), nil)

	h.DeleteScalingPolicy(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestEvaluateScalingPolicy(t *testing.T) {
	svc := newMockScalingPolicySvc()
	userRepo := newMockUserRepo2()
	h := newScalingPolicyHandler(svc, userRepo)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	workspaceUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	policyUUID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440002")
	c.Set("request_id", "test-req-id")
	c.Set("user_uuid", uuid.MustParse("550e8400-e29b-41d4-a716-446655440001"))
	c.Params = gin.Params{
		{Key: "workspace_uuid", Value: workspaceUUID.String()},
		{Key: "uuid", Value: policyUUID.String()},
	}

	userRepo.On("EnsureWorkspaceMembership", mock.Anything, mock.Anything, workspaceUUID).Return(nil)
	svc.On("EvaluatePolicy", mock.Anything, policyUUID.String(), 82.5).Return(&service.PolicyEvaluationResult{
		Action:      "scale_up",
		Recommended: 3,
		Reason:      "metric 82.50 exceeds threshold 75.00",
	}, nil)

	body, _ := json.Marshal(map[string]any{"current_metric": 82.5})
	c.Request = httptest.NewRequest(http.MethodPost, "/workspaces/"+workspaceUUID.String()+"/scaling-policies/"+policyUUID.String()+"/evaluate", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	h.EvaluateScalingPolicy(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp PolicyEvaluationResponse
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "scale_up", resp.Action)
	assert.Equal(t, 3, resp.Recommended)
}
