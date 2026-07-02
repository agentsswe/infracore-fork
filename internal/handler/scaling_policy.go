package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

// CreateScalingPolicyRequest represents the create scaling policy request payload.
// @Description Create scaling policy request.
type CreateScalingPolicyRequest struct {
	Name            string  `binding:"required,max=255"             example:"cpu-scale-policy"     json:"name"`
	Description     string  `binding:"max=1000"                      example:"Scale based on CPU"    json:"description"`
	MetricType      string  `binding:"required,max=50"               example:"cpu"                  json:"metric_type"`
	Threshold       float64 `binding:"required"                      example:"75.0"                 json:"threshold"`
	ScaleUpStep     int     `binding:"required,min=0"                example:"2"                    json:"scale_up_step"`
	ScaleDownStep   int     `binding:"required,min=0"                example:"1"                    json:"scale_down_step"`
	MinReplicas     int     `binding:"required,min=0"                example:"1"                    json:"min_replicas"`
	MaxReplicas     int     `binding:"required,min=0"                example:"10"                   json:"max_replicas"`
	CooldownSeconds int     `binding:"required,min=0"                example:"300"                  json:"cooldown_seconds"`
	Enabled         bool    `example:"true"                          json:"enabled"`
}

// UpdateScalingPolicyRequest represents the update scaling policy request payload.
// @Description Update scaling policy request.
type UpdateScalingPolicyRequest struct {
	Name            string  `binding:"max=255"                       example:"cpu-scale-policy"     json:"name,omitempty"`
	Description     string  `binding:"max=1000"                      example:"Scale based on CPU"    json:"description,omitempty"`
	MetricType      string  `binding:"max=50"                        example:"cpu"                  json:"metric_type,omitempty"`
	Threshold       float64 `example:"75.0"                          json:"threshold,omitempty"`
	ScaleUpStep     int     `binding:"min=0"                         example:"2"                    json:"scale_up_step,omitempty"`
	ScaleDownStep   int     `binding:"min=0"                         example:"1"                    json:"scale_down_step,omitempty"`
	MinReplicas     int     `binding:"min=0"                         example:"1"                    json:"min_replicas,omitempty"`
	MaxReplicas     int     `binding:"min=0"                         example:"10"                   json:"max_replicas,omitempty"`
	CooldownSeconds int     `binding:"min=0"                         example:"300"                  json:"cooldown_seconds,omitempty"`
	Enabled         *bool   `example:"true"                          json:"enabled,omitempty"`
}

// EvaluateScalingPolicyRequest represents the evaluate scaling policy request payload.
// @Description Evaluate scaling policy request.
type EvaluateScalingPolicyRequest struct {
	CurrentMetric float64 `binding:"required" example:"82.5" json:"current_metric"`
}

// ScalingPolicyResponse represents a single scaling policy in responses.
// @Description Scaling policy information.
type ScalingPolicyResponse struct {
	UUID            string    `example:"550e8400-e29b-41d4-a716-446655440000" json:"uuid"`
	Name            string    `example:"cpu-scale-policy"                   json:"name"`
	Description     string    `example:"Scale based on CPU"                 json:"description"`
	WorkspaceUUID   string    `example:"550e8400-e29b-41d4-a716-446655440000" json:"workspace_uuid"`
	MetricType      string    `example:"cpu"                                json:"metric_type"`
	Threshold       float64   `example:"75.0"                               json:"threshold"`
	ScaleUpStep     int       `example:"2"                                  json:"scale_up_step"`
	ScaleDownStep   int       `example:"1"                                  json:"scale_down_step"`
	MinReplicas     int       `example:"1"                                  json:"min_replicas"`
	MaxReplicas     int       `example:"10"                                 json:"max_replicas"`
	CooldownSeconds int       `example:"300"                                json:"cooldown_seconds"`
	Enabled         bool      `example:"true"                               json:"enabled"`
	CreatedAt       time.Time `example:"2024-01-15T10:30:00Z"                 json:"created_at"`
	UpdatedAt       time.Time `example:"2024-01-15T10:30:00Z"                 json:"updated_at"`
}

// ListScalingPoliciesResponse represents the list scaling policies response.
// @Description List of scaling policies.
type ListScalingPoliciesResponse struct {
	Policies []ScalingPolicyResponse `json:"policies"`
}

// PolicyEvaluationResponse represents the evaluate scaling policy response.
// @Description Policy evaluation result.
type PolicyEvaluationResponse struct {
	Action      string `example:"scale_up" json:"action"`
	Recommended int    `example:"3"        json:"recommended"`
	Reason      string `example:"metric 82.50 exceeds threshold 75.00" json:"reason"`
}

type ScalingPolicyHandler struct {
	scalingPolicyService domain.ScalingPolicyService
	userRepo             domain.UserRepository
	logger               *zap.Logger
}

func NewScalingPolicyHandler(
	scalingPolicyService domain.ScalingPolicyService,
	userRepo domain.UserRepository,
	logger *zap.Logger,
) *ScalingPolicyHandler {
	return &ScalingPolicyHandler{
		scalingPolicyService: scalingPolicyService,
		userRepo:             userRepo,
		logger:               logger,
	}
}

// CreateScalingPolicy godoc
// @Summary      Create a new scaling policy
// @Description  Create a new scaling policy within a workspace
// @Tags         ScalingPolicies
// @Accept       json
// @Produce      json
// @Param        workspace_uuid  path      string                       true  "Workspace UUID"
// @Param        request         body      CreateScalingPolicyRequest   true  "Scaling policy details"
// @Success      201             {object}  ScalingPolicyResponse
// @Failure      400             {object}  ValidationErrorsResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      409             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/scaling-policies [post]
func (h *ScalingPolicyHandler) CreateScalingPolicy(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	logger = logger.With(zap.String("workspace_uuid", workspaceUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not belong to workspace",
				zap.String("user_uuid", userUUID.String()),
				zap.String("workspace_uuid", workspaceUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user workspace membership", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	var req CreateScalingPolicyRequest

	err = c.ShouldBindJSON(&req)
	if err != nil {
		logger.Debug("Invalid create scaling policy request", zap.Error(err))

		errs := SanitizeValidationErrors(err, req)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, ValidationErrorsResponse{Errors: toSwaggerValidationErrors(errs)})

			return
		}

		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid request"})

		return
	}

	logger.Debug("Processing create scaling policy request",
		zap.String("name", req.Name))

	policy := &domain.ScalingPolicy{
		Name:            req.Name,
		Description:     req.Description,
		WorkspaceUUID:   workspaceUUID.String(),
		MetricType:      req.MetricType,
		Threshold:       req.Threshold,
		ScaleUpStep:     req.ScaleUpStep,
		ScaleDownStep:   req.ScaleDownStep,
		MinReplicas:     req.MinReplicas,
		MaxReplicas:     req.MaxReplicas,
		CooldownSeconds: req.CooldownSeconds,
		Enabled:         req.Enabled,
	}

	createdPolicy, err := h.scalingPolicyService.CreatePolicy(c.Request.Context(), policy)
	if err != nil {
		logger.Error("Create scaling policy failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Scaling policy created successfully",
		zap.String("uuid", createdPolicy.UUID),
		zap.String("name", createdPolicy.Name))
	c.JSON(http.StatusCreated, h.mapScalingPolicyToResponse(createdPolicy))
}

// ListScalingPolicies godoc
// @Summary      List scaling policies in a workspace
// @Description  Returns all scaling policies belonging to the specified workspace
// @Tags         ScalingPolicies
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Success      200             {object}  ListScalingPoliciesResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/scaling-policies [get]
func (h *ScalingPolicyHandler) ListScalingPolicies(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	logger = logger.With(zap.String("workspace_uuid", workspaceUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not belong to workspace",
				zap.String("user_uuid", userUUID.String()),
				zap.String("workspace_uuid", workspaceUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user workspace membership", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Debug("Processing list scaling policies request")

	policies, err := h.scalingPolicyService.ListPoliciesByWorkspace(c.Request.Context(), workspaceUUID.String())
	if err != nil {
		logger.Error("List scaling policies failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Scaling policies listed successfully", zap.Int("count", len(policies)))

	response := make([]ScalingPolicyResponse, 0, len(policies))
	for _, policy := range policies {
		response = append(response, h.mapScalingPolicyToResponse(&policy))
	}

	c.JSON(http.StatusOK, ListScalingPoliciesResponse{Policies: response})
}

// GetScalingPolicy godoc
// @Summary      Get a scaling policy
// @Description  Returns detailed information about a specific scaling policy
// @Tags         ScalingPolicies
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Scaling Policy UUID"
// @Success      200             {object}  ScalingPolicyResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/scaling-policies/{uuid} [get]
func (h *ScalingPolicyHandler) GetScalingPolicy(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	logger = logger.With(zap.String("workspace_uuid", workspaceUUID.String()))

	policyUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger = logger.With(zap.String("policy_uuid", policyUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not belong to workspace",
				zap.String("user_uuid", userUUID.String()),
				zap.String("workspace_uuid", workspaceUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user workspace membership", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Debug("Processing get scaling policy request")

	policy, err := h.scalingPolicyService.GetPolicy(c.Request.Context(), policyUUID.String())
	if err != nil {
		if errors.Is(err, domain.ErrScalingPolicyNotFound) {
			logger.Warn("Scaling policy not found", zap.String("uuid", policyUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "scaling policy not found"})

			return
		}

		logger.Error("Get scaling policy failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	c.JSON(http.StatusOK, h.mapScalingPolicyToResponse(policy))
}

// UpdateScalingPolicy godoc
// @Summary      Update a scaling policy
// @Description  Updates an existing scaling policy within a workspace
// @Tags         ScalingPolicies
// @Accept       json
// @Produce      json
// @Param        workspace_uuid  path      string                       true  "Workspace UUID"
// @Param        uuid            path      string                       true  "Scaling Policy UUID"
// @Param        request         body      UpdateScalingPolicyRequest   true  "Scaling policy update details"
// @Success      200             {object}  ScalingPolicyResponse
// @Failure      400             {object}  ValidationErrorsResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/scaling-policies/{uuid} [put]
func (h *ScalingPolicyHandler) UpdateScalingPolicy(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	logger = logger.With(zap.String("workspace_uuid", workspaceUUID.String()))

	policyUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger = logger.With(zap.String("policy_uuid", policyUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not belong to workspace",
				zap.String("user_uuid", userUUID.String()),
				zap.String("workspace_uuid", workspaceUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user workspace membership", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	var req UpdateScalingPolicyRequest

	err = c.ShouldBindJSON(&req)
	if err != nil {
		logger.Debug("Invalid update scaling policy request", zap.Error(err))

		errs := SanitizeValidationErrors(err, req)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, ValidationErrorsResponse{Errors: toSwaggerValidationErrors(errs)})

			return
		}

		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid request"})

		return
	}

	logger.Debug("Processing update scaling policy request")

	existingPolicy, err := h.scalingPolicyService.GetPolicy(c.Request.Context(), policyUUID.String())
	if err != nil {
		if errors.Is(err, domain.ErrScalingPolicyNotFound) {
			logger.Warn("Scaling policy not found", zap.String("uuid", policyUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "scaling policy not found"})

			return
		}

		logger.Error("Get scaling policy for update failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	if req.Name != "" {
		existingPolicy.Name = req.Name
	}
	if req.Description != "" {
		existingPolicy.Description = req.Description
	}
	if req.MetricType != "" {
		existingPolicy.MetricType = req.MetricType
	}
	if req.Threshold != 0 {
		existingPolicy.Threshold = req.Threshold
	}
	if req.ScaleUpStep != 0 {
		existingPolicy.ScaleUpStep = req.ScaleUpStep
	}
	if req.ScaleDownStep != 0 {
		existingPolicy.ScaleDownStep = req.ScaleDownStep
	}
	if req.MinReplicas != 0 {
		existingPolicy.MinReplicas = req.MinReplicas
	}
	if req.MaxReplicas != 0 {
		existingPolicy.MaxReplicas = req.MaxReplicas
	}
	if req.CooldownSeconds != 0 {
		existingPolicy.CooldownSeconds = req.CooldownSeconds
	}
	if req.Enabled != nil {
		existingPolicy.Enabled = *req.Enabled
	}

	updatedPolicy, err := h.scalingPolicyService.UpdatePolicy(c.Request.Context(), existingPolicy)
	if err != nil {
		logger.Error("Update scaling policy failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Scaling policy updated successfully",
		zap.String("uuid", updatedPolicy.UUID),
		zap.String("name", updatedPolicy.Name))
	c.JSON(http.StatusOK, h.mapScalingPolicyToResponse(updatedPolicy))
}

// DeleteScalingPolicy godoc
// @Summary      Delete a scaling policy
// @Description  Deletes a scaling policy from a workspace
// @Tags         ScalingPolicies
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Scaling Policy UUID"
// @Success      200             {object}  MessageResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/scaling-policies/{uuid} [delete]
func (h *ScalingPolicyHandler) DeleteScalingPolicy(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	logger = logger.With(zap.String("workspace_uuid", workspaceUUID.String()))

	policyUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger = logger.With(zap.String("policy_uuid", policyUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not belong to workspace",
				zap.String("user_uuid", userUUID.String()),
				zap.String("workspace_uuid", workspaceUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user workspace membership", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Debug("Processing delete scaling policy request")

	err = h.scalingPolicyService.DeletePolicy(c.Request.Context(), policyUUID.String())
	if err != nil {
		if errors.Is(err, domain.ErrScalingPolicyNotFound) {
			logger.Warn("Scaling policy not found", zap.String("uuid", policyUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "scaling policy not found"})

			return
		}

		logger.Error("Delete scaling policy failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Scaling policy deleted successfully", zap.String("uuid", policyUUID.String()))
	c.JSON(http.StatusOK, MessageResponse{Message: "scaling policy deleted successfully"})
}

// EvaluateScalingPolicy godoc
// @Summary      Evaluate a scaling policy
// @Description  Evaluates a scaling policy against a current metric value and returns the recommended action
// @Tags         ScalingPolicies
// @Accept       json
// @Produce      json
// @Param        workspace_uuid  path      string                          true  "Workspace UUID"
// @Param        uuid            path      string                          true  "Scaling Policy UUID"
// @Param        request         body      EvaluateScalingPolicyRequest    true  "Current metric value"
// @Success      200             {object}  PolicyEvaluationResponse
// @Failure      400             {object}  ValidationErrorsResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/scaling-policies/{uuid}/evaluate [post]
func (h *ScalingPolicyHandler) EvaluateScalingPolicy(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	logger = logger.With(zap.String("workspace_uuid", workspaceUUID.String()))

	policyUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger = logger.With(zap.String("policy_uuid", policyUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not belong to workspace",
				zap.String("user_uuid", userUUID.String()),
				zap.String("workspace_uuid", workspaceUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user workspace membership", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	var req EvaluateScalingPolicyRequest

	err = c.ShouldBindJSON(&req)
	if err != nil {
		logger.Debug("Invalid evaluate scaling policy request", zap.Error(err))

		errs := SanitizeValidationErrors(err, req)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, ValidationErrorsResponse{Errors: toSwaggerValidationErrors(errs)})

			return
		}

		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid request"})

		return
	}

	logger.Debug("Processing evaluate scaling policy request",
		zap.Float64("current_metric", req.CurrentMetric))

	result, err := h.scalingPolicyService.EvaluatePolicy(c.Request.Context(), policyUUID.String(), req.CurrentMetric)
	if err != nil {
		if errors.Is(err, domain.ErrScalingPolicyNotFound) {
			logger.Warn("Scaling policy not found", zap.String("uuid", policyUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "scaling policy not found"})

			return
		}

		logger.Error("Evaluate scaling policy failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Scaling policy evaluated",
		zap.String("action", result.Action),
		zap.Int("recommended", result.Recommended),
		zap.String("reason", result.Reason))
	c.JSON(http.StatusOK, PolicyEvaluationResponse{
		Action:      result.Action,
		Recommended: result.Recommended,
		Reason:      result.Reason,
	})
}

func (h *ScalingPolicyHandler) mapScalingPolicyToResponse(policy *domain.ScalingPolicy) ScalingPolicyResponse {
	return ScalingPolicyResponse{
		UUID:            policy.UUID,
		Name:            policy.Name,
		Description:     policy.Description,
		WorkspaceUUID:   policy.WorkspaceUUID,
		MetricType:      policy.MetricType,
		Threshold:       policy.Threshold,
		ScaleUpStep:     policy.ScaleUpStep,
		ScaleDownStep:   policy.ScaleDownStep,
		MinReplicas:     policy.MinReplicas,
		MaxReplicas:     policy.MaxReplicas,
		CooldownSeconds: policy.CooldownSeconds,
		Enabled:         policy.Enabled,
		CreatedAt:       policy.CreatedAt,
		UpdatedAt:       policy.UpdatedAt,
	}
}

func (h *ScalingPolicyHandler) handleUUIDParamError(c *gin.Context, logger *zap.Logger, err error, paramName string) {
	var paramErr *ParamError
	if errors.As(err, &paramErr) {
		switch {
		case errors.Is(paramErr.Err, errParamMissing):
			logger.Warn("Missing param in path", zap.String("param", paramName))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: paramName + " required in path"})
		case errors.Is(paramErr.Err, errParamInvalid):
			logger.Warn("Invalid param", zap.String("param", paramName), zap.String("value", paramErr.Value))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid " + paramName})
		default:
			logger.Error("Failed to resolve param", zap.String("param", paramName), zap.Error(err))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid " + paramName})
		}
	} else {
		logger.Error("Failed to resolve param", zap.String("param", paramName), zap.Error(err))
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid " + paramName})
	}
}
