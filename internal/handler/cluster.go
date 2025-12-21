package handler

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

// CreateClusterRequest represents the create cluster request payload.
// @Description Create cluster request.
type CreateClusterRequest struct {
	Name        string    `binding:"required"              example:"my-cluster"                           json:"name"`
	Description string    `example:"My production cluster" json:"description,omitempty"`
	Tags        []string  `example:"production,us-east"    json:"tags,omitempty"`
	VersionUUID uuid.UUID `binding:"required"              example:"550e8400-e29b-41d4-a716-446655440000" json:"version_uuid"`
	PodCIDR     string    `binding:"required"              example:"10.244.0.0/16"                        json:"pod_cidr"`
	ServiceCIDR string    `binding:"required"              example:"10.96.0.0/12"                         json:"service_cidr"`
	PlanUUID    uuid.UUID `binding:"required"              example:"550e8400-e29b-41d4-a716-446655440000" json:"plan_uuid"`
}

// ClusterResponse represents a cluster in responses.
// @Description Cluster information.
type ClusterResponse struct {
	UUID             uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"uuid"`
	Name             string    `example:"my-cluster"                           json:"name"`
	Description      string    `example:"My production cluster"                json:"description"`
	Tags             []string  `example:"production,us-east"                   json:"tags"`
	SeedClusterUUID  uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"seed_cluster_uuid"`
	WorkspaceUUID    uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"workspace_uuid"`
	VersionUUID      uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"version_uuid"`
	PodCIDR          string    `example:"10.244.0.0/16"                        json:"pod_cidr"`
	ServiceCIDR      string    `example:"10.96.0.0/12"                         json:"service_cidr"`
	PlanUUID         uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"plan_uuid"`
	PlanName         string    `example:"starter"                              json:"plan_name,omitempty"`
	Version          string    `example:"1.29.0"                               json:"version,omitempty"`
	ClusterReady     bool      `example:"true"                                 json:"cluster_ready"`
	HeadscaleCreated bool      `example:"true"                                 json:"headscale_created"`
	ExternalAddress  string    `example:"cluster.seed1.us-east.infrado.cloud"  json:"external_address,omitempty"`
	NetworkType      string    `example:"calico"                               json:"network_type,omitempty"`
	CreatedAt        time.Time `example:"2024-01-15T10:30:00Z"                 json:"created_at"`
	UpdatedAt        time.Time `example:"2024-01-15T10:30:00Z"                 json:"updated_at"`
}

// ListClustersResponse represents the list clusters response.
// @Description List of clusters.
type ListClustersResponse struct {
	Clusters []ClusterResponse `json:"clusters"`
}

// CreateJoinTokenRequest represents the create join token request payload.
// @Description Create join token request.
type CreateJoinTokenRequest struct {
	Name       string `binding:"required" example:"worker-token" json:"name"`
	Expiration string `binding:"required" example:"24h"          json:"expiration"`
}

// GetJoinTokenResponse represents the get join token response.
// @Description Join token response with encoded token bundle.
type GetJoinTokenResponse struct {
	Token   string `example:"eyJ2ZXJzaW9uIjoxLC..." json:"token"`
	Version int    `example:"1"                     json:"version"`
}

// JoinTokenInfo represents a single join token in list responses.
// @Description Join token information.
type JoinTokenInfo struct {
	Name       string    `example:"worker-token"         json:"name"`
	Expiration string    `example:"2024-01-16T10:30:00Z" json:"expiration"`
	CreatedAt  time.Time `example:"2024-01-15T10:30:00Z" json:"created_at"`
}

// ListJoinTokensResponse represents the list join tokens response.
// @Description List of join tokens.
type ListJoinTokensResponse struct {
	Tokens []JoinTokenInfo `json:"tokens"`
}

// NodeResponse represents a Kubernetes node in responses.
// @Description Kubernetes node information.
type NodeResponse struct {
	Name              string    `example:"node-1"               json:"name"`
	Status            string    `example:"Ready"                json:"status"`
	Roles             []string  `example:"worker"               json:"roles"`
	InternalIP        string    `example:"10.0.0.5"             json:"internal_ip,omitempty"`
	ExternalIP        string    `example:"203.0.113.5"          json:"external_ip,omitempty"`
	KubeletVersion    string    `example:"v1.29.0"              json:"kubelet_version"`
	ContainerRuntime  string    `example:"containerd://1.7.0"   json:"container_runtime"`
	OperatingSystem   string    `example:"linux"                json:"operating_system"`
	Architecture      string    `example:"amd64"                json:"architecture"`
	SchedulingEnabled bool      `example:"true"                 json:"scheduling_enabled"`
	CreatedAt         time.Time `example:"2024-01-15T10:30:00Z" json:"created_at"`
}

// ListNodesResponse represents the list of Kubernetes nodes response.
// @Description List of Kubernetes nodes.
type ListNodesResponse struct {
	Nodes []NodeResponse `json:"nodes"`
}

var (
	errTokenNotFound        = errors.New("token not found")
	errTokenNotReady        = errors.New("token not ready")
	errTokenAlreadyExists   = errors.New("token with this name already exists")
	errTokenCreationFailure = errors.New("failed to create token")
	errTokenFetchFailure    = errors.New("failed to fetch token")
	errTokenVerifyFailure   = errors.New("failed to verify token existence")
)

type ClusterHandler struct {
	clusterRepo                   domain.ClusterRepository
	clusterSvc                    *service.ClusterService
	clusterPlanRepo               domain.ClusterPlanRepository
	userRepo                      domain.UserRepository
	headscaleSvc                  *service.HeadscaleService
	k0sTokenSvc                   *service.K0sTokenService
	headscaleDomainTemplate       string
	workloadClusterDomainTemplate string
	logger                        *zap.Logger
}

func NewClusterHandler(
	clusterRepo domain.ClusterRepository,
	clusterSvc *service.ClusterService,
	clusterPlanRepo domain.ClusterPlanRepository,
	userRepo domain.UserRepository,
	headscaleSvc *service.HeadscaleService,
	k0sTokenSvc *service.K0sTokenService,
	headscaleDomainTemplate string,
	workloadClusterDomainTemplate string,
	logger *zap.Logger,
) *ClusterHandler {
	return &ClusterHandler{
		clusterRepo:                   clusterRepo,
		clusterSvc:                    clusterSvc,
		clusterPlanRepo:               clusterPlanRepo,
		userRepo:                      userRepo,
		headscaleSvc:                  headscaleSvc,
		k0sTokenSvc:                   k0sTokenSvc,
		headscaleDomainTemplate:       headscaleDomainTemplate,
		workloadClusterDomainTemplate: workloadClusterDomainTemplate,
		logger:                        logger,
	}
}

var (
	errCreateClusterPayloadInvalid = errors.New("invalid payload")
	errCreateClusterPlanUUID       = errors.New("invalid cluster plan uuid")
	errCreateClusterVersionUUID    = errors.New("invalid version uuid")
	errCreateClusterPodCIDR        = errors.New("invalid pod cidr")
	errCreateClusterServiceCIDR    = errors.New("invalid service cidr")
)

// ListClusters godoc
// @Summary      List clusters in a workspace
// @Description  Returns all clusters belonging to the specified workspace. User must be a member of the workspace.
// @Tags         Clusters
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Success      200             {object}  ListClustersResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters [get]
func (h *ClusterHandler) ListClusters(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	// Workspace UUID comes from URL param
	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	// Verify current user belongs to the workspace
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
			logger.Warn("User does not belong to workspace", zap.String("user_uuid", userUUID.String()), zap.String("workspace_uuid", workspaceUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user workspace membership", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Debug("Processing list clusters for workspace",
		zap.String("workspace_uuid", workspaceUUID.String()))

	clusters, err := h.clusterRepo.FindByWorkspaceUUID(
		c.Request.Context(),
		workspaceUUID,
		domain.ClusterQueryOptions{
			PreloadPlan:           true,
			PreloadClusterVersion: true,
			PreloadSeedCluster:    true,
		})
	if err != nil {
		logger.Error("List clusters by workspace failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Clusters listed successfully", zap.Int("count", len(clusters)))

	response := make([]ClusterResponse, 0, len(clusters))
	for _, cluster := range clusters {
		response = append(response, h.formatClusterResponse(cluster))
	}

	c.JSON(http.StatusOK, ListClustersResponse{Clusters: response})
}

// CreateCluster godoc
// @Summary      Create a new cluster
// @Description  Creates a new Kubernetes cluster within a workspace and places it on the optimal seed based on current capacity and scoring.
// @Tags         Clusters
// @Accept       json
// @Produce      json
// @Param        workspace_uuid  path      string                true  "Workspace UUID"
// @Param        request         body      CreateClusterRequest  true  "Cluster configuration"
// @Success      201             {object}  ClusterResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Failure      503             {object}  ErrorResponse  "Insufficient capacity"
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters [post]
func (h *ClusterHandler) CreateCluster(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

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

	cluster, err := h.decodeCreateClusterRequest(c, workspaceUUID)
	if err != nil {
		switch {
		case errors.Is(err, errCreateClusterPayloadInvalid):
			logger.Warn("Invalid create cluster payload", zap.Error(err))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid payload"})
		case errors.Is(err, errCreateClusterPlanUUID):
			logger.Warn("Invalid cluster plan UUID in payload",
				zap.String("workspace_uuid", workspaceUUID.String()),
				zap.Error(err))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid cluster plan uuid"})
		case errors.Is(err, errCreateClusterVersionUUID):
			logger.Warn("Invalid cluster version UUID in payload",
				zap.String("workspace_uuid", workspaceUUID.String()),
				zap.Error(err))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid version uuid"})
		case errors.Is(err, errCreateClusterPodCIDR):
			logger.Warn("Invalid pod CIDR in payload",
				zap.String("workspace_uuid", workspaceUUID.String()),
				zap.Error(err))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid pod cidr"})
		case errors.Is(err, errCreateClusterServiceCIDR):
			logger.Warn("Invalid service CIDR in payload",
				zap.String("workspace_uuid", workspaceUUID.String()),
				zap.Error(err))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid service cidr"})
		default:
			logger.Error("Unexpected error decoding create cluster payload", zap.Error(err))
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid payload"})
		}

		return
	}

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	createdCluster, err := h.clusterSvc.CreateCluster(c.Request.Context(), cluster, &region.UUID)
	if err != nil {
		logger.Error("Failed to create cluster",
			zap.String("workspace_uuid", workspaceUUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("plan_uuid", cluster.PlanUUID.String()),
			zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Cluster created successfully",
		zap.String("cluster_uuid", createdCluster.UUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()),
		zap.String("plan_uuid", createdCluster.PlanUUID.String()),
		zap.String("user_uuid", userUUID.String()))

	c.JSON(http.StatusCreated, h.formatClusterResponse(createdCluster))
}

// GetCluster godoc
// @Summary      Get cluster details
// @Description  Returns detailed information about a specific cluster including its ready status
// @Tags         Clusters
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Cluster UUID"
// @Success      200             {object}  ClusterResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters/{uuid} [get]
func (h *ClusterHandler) GetCluster(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	clusterUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger.Debug("Processing get cluster request",
		zap.String("uuid", clusterUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not have access to cluster", zap.String("user_uuid", userUUID.String()), zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user cluster access", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	cluster, err := h.clusterRepo.FindByUUID(c.Request.Context(), clusterUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterNotFound) {
			logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

			return
		}

		logger.Error("Get cluster failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	c.JSON(http.StatusOK, h.formatClusterResponse(cluster))
}

// DeleteCluster godoc
// @Summary      Delete a cluster
// @Description  Marks a cluster for deletion and initiates async cleanup of cluster resources
// @Tags         Clusters
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Cluster UUID"
// @Success      200             {object}  MessageResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters/{uuid} [delete]
func (h *ClusterHandler) DeleteCluster(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	clusterUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger.Debug("Processing delete cluster request",
		zap.String("uuid", clusterUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not have access to cluster",
				zap.String("user_uuid", userUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user cluster access", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	cluster, err := h.clusterRepo.FindByUUID(c.Request.Context(), clusterUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterNotFound) {
			logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

			return
		}

		logger.Error("Failed to find cluster", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	err = h.clusterSvc.DeleteCluster(c.Request.Context(), cluster)
	if err != nil {
		logger.Error("Failed to delete cluster",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Cluster deletion initiated",
		zap.String("cluster_uuid", clusterUUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("user_uuid", userUUID.String()))

	c.JSON(http.StatusOK, MessageResponse{Message: "cluster marked for deletion"})
}

type createJoinTokenRequest struct {
	Name       string `binding:"required" json:"name"`
	Expiration string `binding:"required" json:"expiration"`
}

// CreateJoinToken godoc
// @Summary      Create a join token
// @Description  Creates a Headscale preauth key and k0s join token for adding nodes to the cluster
// @Tags         Clusters
// @Accept       json
// @Produce      json
// @Param        workspace_uuid  path      string                  true  "Workspace UUID"
// @Param        uuid            path      string                  true  "Cluster UUID"
// @Param        request         body      CreateJoinTokenRequest  true  "Token configuration"
// @Success      201             {object}  MessageResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      409             {object}  ErrorResponse  "Token already exists"
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters/{uuid}/join-token [post]
func (h *ClusterHandler) CreateJoinToken(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	clusterUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger.Debug("Processing create join token request",
		zap.String("cluster_uuid", clusterUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not have access to cluster",
				zap.String("user_uuid", userUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user cluster access", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	// Parse request body
	var req createJoinTokenRequest

	err = c.ShouldBindJSON(&req)
	if err != nil {
		logger.Warn("Invalid create join token request", zap.Error(err))
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request payload"})

		return
	}

	// Parse expiration duration
	expirationDuration, err := time.ParseDuration(req.Expiration)
	if err != nil {
		logger.Warn("Invalid expiration duration format",
			zap.String("expiration", req.Expiration),
			zap.Error(err))
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid expiration format, use duration string (e.g., '1h', '30m', '24h')"})

		return
	}

	cluster, err := h.clusterRepo.FindByUUID(c.Request.Context(), clusterUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterNotFound) {
			logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

			return
		}

		logger.Error("Failed to find cluster", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	// Use cluster UUID as namespace (lowercased) - each cluster has its own Headscale instance
	namespace := cluster.GetNamespace()

	// Generate distinct token names for Headscale and k0s to avoid secret name conflicts
	// Use user-provided name as base
	headscaleTokenName := h.getHeadscaleTokenName(req.Name)
	k0sTokenName := h.getK0sTokenName(req.Name)

	// Check if tokens already exist to prevent duplicates
	err = h.ensureTokensDoNotExist(c.Request.Context(), namespace, headscaleTokenName, k0sTokenName, cluster.SeedCluster.Slug)
	if err != nil {
		logger.Warn("Token with this name already exists",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("token_name", req.Name),
			zap.Error(err))
		c.JSON(http.StatusConflict, ErrorResponse{Error: "token with this name already exists"})

		return
	}

	// Create the Headscale preauth key first
	headscaleSecretName, k0sTokenResourceName, err := h.generateJoinTokens(c.Request.Context(), logger, cluster, namespace, headscaleTokenName, k0sTokenName, req.Expiration, expirationDuration)
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to create token"})

		return
	}

	logger.Info("Join tokens created successfully",
		zap.String("cluster_uuid", clusterUUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("namespace", namespace),
		zap.String("user_uuid", userUUID.String()),
		zap.String("headscale_token_name", headscaleTokenName),
		zap.String("k0s_token_name", k0sTokenName),
		zap.String("expiration", req.Expiration),
		zap.String("headscale_secret_name", headscaleSecretName),
		zap.String("k0s_token_resource_name", k0sTokenResourceName))

	c.JSON(http.StatusCreated, MessageResponse{Message: "join token created successfully"})
}

// GetJoinToken godoc
// @Summary      Get a join token
// @Description  Retrieves a previously created join token bundle (Headscale + k0s) as a base64 encoded envelope
// @Tags         Clusters
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Cluster UUID"
// @Param        token_name      path      string  true  "Token name"
// @Success      200             {object}  GetJoinTokenResponse
// @Success      202             {object}  MessageResponse  "Token not ready yet"
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      409             {object}  ErrorResponse  "Cluster not yet scheduled"
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters/{uuid}/join-token/{token_name} [get]
func (h *ClusterHandler) GetJoinToken(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	clusterUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not have access to cluster",
				zap.String("user_uuid", userUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user cluster access", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	cluster, err := h.clusterRepo.FindByUUID(c.Request.Context(), clusterUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterNotFound) {
			logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

			return
		}

		logger.Error("Failed to find cluster", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	if cluster.SeedCluster == nil {
		logger.Error("Cluster missing seed cluster reference",
			zap.String("cluster_uuid", cluster.UUID.String()))
		c.JSON(http.StatusConflict, ErrorResponse{Error: "cluster not yet scheduled"})

		return
	}

	// Get token name from URL path parameter
	tokenName, err := getStringParam(c, "token_name")
	if err != nil {
		logger.Warn("Missing token name in path",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.Error(err))
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "token_name required in path"})

		return
	}

	namespace := cluster.GetNamespace()
	headscaleTokenName := h.getHeadscaleTokenName(tokenName)
	k0sTokenName := h.getK0sTokenName(tokenName)
	seedSlug := cluster.SeedCluster.Slug

	headscaleToken, err := h.fetchHeadscaleToken(c.Request.Context(), logger, namespace, headscaleTokenName, seedSlug, cluster.UUID)
	if err != nil {
		h.handleFetchTokenError(c, err)

		return
	}

	k0sToken, err := h.fetchK0sToken(c.Request.Context(), logger, namespace, k0sTokenName, seedSlug, cluster.UUID)
	if err != nil {
		h.handleFetchTokenError(c, err)

		return
	}

	headscaleURL, err := h.renderHeadscaleURL(cluster, region)
	if err != nil {
		logger.Error("Failed to render Headscale URL",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to render headscale url"})

		return
	}

	envelope := joinTokenEnvelope{
		Version: 1,
		Headscale: headscaleJoinToken{
			URL:   headscaleURL,
			Token: headscaleToken,
		},
		K0s: k0sJoinToken{
			Token: k0sToken,
		},
	}

	encoded, err := envelope.Encode()
	if err != nil {
		logger.Error("Failed to encode join token payload",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to encode token"})

		return
	}

	logger.Info("Join token bundle retrieved",
		zap.String("cluster_uuid", cluster.UUID.String()),
		zap.String("workspace_uuid", workspaceUUID.String()),
		zap.String("user_uuid", userUUID.String()))

	c.JSON(http.StatusOK, GetJoinTokenResponse{
		Token:   encoded,
		Version: envelope.Version,
	})
}

// DeleteJoinToken godoc
// @Summary      Delete a join token
// @Description  Deletes a previously created join token (both Headscale and k0s tokens)
// @Tags         Clusters
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Cluster UUID"
// @Param        token_name      path      string  true  "Token name"
// @Success      200             {object}  MessageResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      409             {object}  ErrorResponse  "Cluster not yet scheduled"
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters/{uuid}/join-token/{token_name} [delete]
func (h *ClusterHandler) DeleteJoinToken(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	clusterUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger.Debug("Processing delete join token request",
		zap.String("cluster_uuid", clusterUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not have access to cluster",
				zap.String("user_uuid", userUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user cluster access", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	cluster, err := h.clusterRepo.FindByUUID(c.Request.Context(), clusterUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterNotFound) {
			logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

			return
		}

		logger.Error("Failed to find cluster", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	if cluster.SeedCluster == nil {
		logger.Error("Cluster missing seed cluster reference",
			zap.String("cluster_uuid", cluster.UUID.String()))
		c.JSON(http.StatusConflict, ErrorResponse{Error: "cluster not yet scheduled"})

		return
	}

	// Get token name from URL path parameter
	tokenName, err := getStringParam(c, "token_name")
	if err != nil {
		logger.Warn("Missing token name in path",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.Error(err))
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "token_name required in path"})

		return
	}

	namespace := cluster.GetNamespace()
	headscaleTokenName := h.getHeadscaleTokenName(tokenName)
	k0sTokenName := h.getK0sTokenName(tokenName)
	seedSlug := cluster.SeedCluster.Slug

	// Check if the token exists before attempting to delete
	headscaleExists, err := h.headscaleSvc.PreAuthKeyExists(c.Request.Context(), namespace, headscaleTokenName, seedSlug)
	if err != nil {
		logger.Error("Failed to check Headscale token existence",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("token_name", tokenName),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to check token existence"})

		return
	}

	k0sExists, err := h.k0sTokenSvc.JoinTokenExists(c.Request.Context(), namespace, k0sTokenName, seedSlug)
	if err != nil {
		logger.Error("Failed to check k0s token existence",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("token_name", tokenName),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to check token existence"})

		return
	}

	if !headscaleExists && !k0sExists {
		logger.Warn("Token not found",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("token_name", tokenName))
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "join token not found"})

		return
	}

	// Delete the Headscale preauth key
	if headscaleExists {
		err = h.headscaleSvc.DeletePreAuthKey(c.Request.Context(), namespace, headscaleTokenName, seedSlug)
		if err != nil {
			logger.Error("Failed to delete Headscale preauth key",
				zap.String("cluster_uuid", clusterUUID.String()),
				zap.String("token_name", tokenName),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to delete token"})

			return
		}
	}

	// Delete the k0s join token
	if k0sExists {
		err = h.k0sTokenSvc.DeleteJoinToken(c.Request.Context(), namespace, k0sTokenName, seedSlug)
		if err != nil {
			logger.Error("Failed to delete k0s join token",
				zap.String("cluster_uuid", clusterUUID.String()),
				zap.String("token_name", tokenName),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to delete token"})

			return
		}
	}

	logger.Info("Join token deleted successfully",
		zap.String("cluster_uuid", clusterUUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("token_name", tokenName),
		zap.String("user_uuid", userUUID.String()))

	c.JSON(http.StatusOK, MessageResponse{Message: "join token deleted successfully"})
}

// ListJoinTokens godoc
// @Summary      List join tokens
// @Description  Lists all join tokens for a specific cluster with their expiration times
// @Tags         Clusters
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Cluster UUID"
// @Success      200             {object}  ListJoinTokensResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      409             {object}  ErrorResponse  "Cluster not yet scheduled"
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters/{uuid}/join-tokens [get]
func (h *ClusterHandler) ListJoinTokens(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	clusterUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger.Debug("Processing list join tokens request",
		zap.String("cluster_uuid", clusterUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not have access to cluster",
				zap.String("user_uuid", userUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user cluster access", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	cluster, err := h.clusterRepo.FindByUUID(c.Request.Context(), clusterUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterNotFound) {
			logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

			return
		}

		logger.Error("Failed to find cluster", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	if cluster.SeedCluster == nil {
		logger.Error("Cluster missing seed cluster reference",
			zap.String("cluster_uuid", cluster.UUID.String()))
		c.JSON(http.StatusConflict, ErrorResponse{Error: "cluster not yet scheduled"})

		return
	}

	namespace := cluster.GetNamespace()
	seedSlug := cluster.SeedCluster.Slug

	preAuthKeyList, err := h.headscaleSvc.ListPreAuthKeys(c.Request.Context(), namespace, seedSlug)
	if err != nil {
		logger.Error("Failed to list preauth keys",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("namespace", namespace),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to list join tokens"})

		return
	}

	tokens := make([]JoinTokenInfo, 0, len(preAuthKeyList.Items))
	for _, key := range preAuthKeyList.Items {
		// Extract the user-provided token name by removing the -headscale-token suffix
		tokenName := h.extractTokenName(key.Name)
		if tokenName == "" {
			// Skip tokens that don't match our naming convention
			logger.Warn("Skipping token with unexpected name format",
				zap.String("token_name", key.Name))

			continue
		}

		tokens = append(tokens, JoinTokenInfo{
			Name:       tokenName,
			Expiration: key.Spec.Expiration,
			CreatedAt:  key.CreationTimestamp.Time,
		})
	}

	logger.Info("Join tokens listed successfully",
		zap.String("cluster_uuid", clusterUUID.String()),
		zap.String("user_uuid", userUUID.String()),
		zap.Int("count", len(tokens)))

	c.JSON(http.StatusOK, ListJoinTokensResponse{Tokens: tokens})
}

// DownloadKubeconfig godoc
// @Summary      Download cluster kubeconfig
// @Description  Downloads the kubeconfig file for accessing the cluster
// @Tags         Clusters
// @Produce      application/x-yaml
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Cluster UUID"
// @Success      200             {file}    string  "Kubeconfig YAML file"
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      409             {object}  ErrorResponse  "Cluster not yet scheduled"
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters/{uuid}/kubeconfig [get]
func (h *ClusterHandler) DownloadKubeconfig(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	clusterUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger.Debug("Processing download kubeconfig request",
		zap.String("cluster_uuid", clusterUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not have access to cluster",
				zap.String("user_uuid", userUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user cluster access", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	cluster, err := h.clusterRepo.FindByUUID(c.Request.Context(), clusterUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterNotFound) {
			logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

			return
		}

		logger.Error("Failed to find cluster", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	if cluster.SeedCluster == nil {
		logger.Error("Cluster missing seed cluster reference",
			zap.String("cluster_uuid", cluster.UUID.String()))
		c.JSON(http.StatusConflict, ErrorResponse{Error: "cluster not yet scheduled"})

		return
	}

	kubeconfig, err := h.clusterSvc.GetKubeconfig(c.Request.Context(), cluster)
	if err != nil {
		if errors.Is(err, service.ErrKubeconfigSecretNotReady) {
			logger.Warn("Kubeconfig not ready for cluster",
				zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusAccepted, MessageResponse{Message: "kubeconfig not ready"})

			return
		}

		logger.Error("Failed to get kubeconfig",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Kubeconfig downloaded successfully",
		zap.String("cluster_uuid", clusterUUID.String()),
		zap.String("cluster_name", cluster.Name),
		zap.String("user_uuid", userUUID.String()))

	filename := cluster.Name + "-kubeconfig.yaml"
	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(http.StatusOK, "application/x-yaml", kubeconfig)
}

// ListNodes godoc
// @Summary      List nodes in a cluster
// @Description  Returns all Kubernetes nodes belonging to the specified cluster
// @Tags         Clusters
// @Produce      json
// @Param        workspace_uuid  path      string  true  "Workspace UUID"
// @Param        uuid            path      string  true  "Cluster UUID"
// @Success      200             {object}  ListNodesResponse
// @Failure      400             {object}  ErrorResponse
// @Failure      401             {object}  ErrorResponse
// @Failure      403             {object}  ErrorResponse
// @Failure      404             {object}  ErrorResponse
// @Failure      409             {object}  ErrorResponse  "Cluster not yet scheduled"
// @Failure      500             {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces/{workspace_uuid}/clusters/{uuid}/nodes [get]
func (h *ClusterHandler) ListNodes(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	region, err := getRegionFromContext(c)
	if err != nil {
		logger.Error("Failed to load region from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger = logger.With(zap.String("region_uuid", region.UUID.String()))

	clusterUUID, err := getUUIDParam(c, "uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "uuid")

		return
	}

	logger.Debug("Processing list cluster nodes request",
		zap.String("uuid", clusterUUID.String()))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Error("Failed to load user UUID from context", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	workspaceUUID, err := getUUIDParam(c, "workspace_uuid")
	if err != nil {
		h.handleUUIDParamError(c, logger, err, "workspace_uuid")

		return
	}

	membershipErr := h.userRepo.EnsureWorkspaceMembership(c.Request.Context(), userUUID, workspaceUUID)
	if membershipErr != nil {
		if errors.Is(membershipErr, domain.ErrForbidden) {
			logger.Warn("User does not have access to cluster",
				zap.String("user_uuid", userUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()))
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "forbidden"})

			return
		}

		logger.Error("Failed to check user cluster access", zap.Error(membershipErr))
		apiErr := SanitizeError(membershipErr)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	cluster, err := h.clusterRepo.FindByUUID(c.Request.Context(), clusterUUID)
	if err != nil {
		if errors.Is(err, domain.ErrClusterNotFound) {
			logger.Warn("Cluster not found", zap.String("uuid", clusterUUID.String()))
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

			return
		}

		logger.Error("Failed to find cluster", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	// Verify cluster belongs to the workspace
	if cluster.WorkspaceUUID != workspaceUUID {
		logger.Warn("Cluster does not belong to workspace",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("workspace_uuid", workspaceUUID.String()))
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "cluster not found"})

		return
	}

	if cluster.SeedCluster == nil {
		logger.Error("Cluster missing seed cluster reference",
			zap.String("cluster_uuid", cluster.UUID.String()))
		c.JSON(http.StatusConflict, ErrorResponse{Error: "cluster not yet scheduled"})

		return
	}

	// List nodes from the workload cluster
	nodes, err := h.clusterSvc.ListNodes(c.Request.Context(), cluster)
	if err != nil {
		logger.Error("Failed to list nodes from cluster",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	// Convert to response format
	response := ListNodesResponse{
		Nodes: make([]NodeResponse, 0, len(nodes)),
	}

	for _, node := range nodes {
		nodeResp := NodeResponse{
			Name:              node.Name,
			Status:            node.Status,
			Roles:             node.Roles,
			InternalIP:        node.InternalIP,
			ExternalIP:        node.ExternalIP,
			KubeletVersion:    node.KubeletVersion,
			ContainerRuntime:  node.ContainerRuntime,
			OperatingSystem:   node.OperatingSystem,
			Architecture:      node.Architecture,
			SchedulingEnabled: node.SchedulingEnabled,
			CreatedAt:         node.CreatedAt,
		}

		response.Nodes = append(response.Nodes, nodeResp)
	}

	logger.Debug("Successfully listed cluster nodes",
		zap.String("cluster_uuid", clusterUUID.String()),
		zap.Int("count", len(response.Nodes)))

	c.JSON(http.StatusOK, response)
}

func (h *ClusterHandler) formatClusterResponse(cluster *domain.Cluster) ClusterResponse {
	response := ClusterResponse{
		UUID:             cluster.UUID,
		Name:             cluster.Name,
		Description:      cluster.Description,
		Tags:             cluster.Tags,
		SeedClusterUUID:  cluster.SeedClusterUUID,
		WorkspaceUUID:    cluster.WorkspaceUUID,
		VersionUUID:      cluster.ClusterVersionUUID,
		PodCIDR:          cluster.PodCIDR,
		ServiceCIDR:      cluster.ServiceCIDR,
		PlanUUID:         cluster.PlanUUID,
		CreatedAt:        cluster.CreatedAt,
		UpdatedAt:        cluster.UpdatedAt,
		ClusterReady:     cluster.ClusterReady,
		HeadscaleCreated: cluster.HeadscaleCreated,
		NetworkType:      "calico", // Network provider is always calico as per cluster_component.go
	}

	if cluster.Plan != nil {
		response.PlanName = cluster.Plan.Name
	}

	if cluster.ClusterVersion != nil {
		response.Version = cluster.ClusterVersion.Name
	}

	// Calculate external address using the domain model method
	response.ExternalAddress = cluster.GetExternalAddress(h.workloadClusterDomainTemplate, cluster.SeedCluster)

	return response
}

func (h *ClusterHandler) handleUUIDParamError(c *gin.Context, logger *zap.Logger, err error, paramName string) {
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

func (h *ClusterHandler) decodeCreateClusterRequest(c *gin.Context, workspaceUUID uuid.UUID) (*domain.Cluster, error) {
	var req CreateClusterRequest

	err := c.ShouldBindJSON(&req)
	if err != nil {
		var validationErrs validator.ValidationErrors
		if errors.As(err, &validationErrs) {
			for _, fieldErr := range validationErrs {
				switch fieldErr.Field() {
				case "PlanUUID":
					return nil, errCreateClusterPlanUUID
				case "VersionUUID":
					return nil, errCreateClusterVersionUUID
				case "PodCIDR":
					return nil, errCreateClusterPodCIDR
				case "ServiceCIDR":
					return nil, errCreateClusterServiceCIDR
				}
			}
		}

		return nil, errCreateClusterPayloadInvalid
	}

	podCIDRPrefix, err := netip.ParsePrefix(req.PodCIDR)
	if err != nil {
		return nil, errCreateClusterPodCIDR
	}

	serviceCIDRPrefix, err := netip.ParsePrefix(req.ServiceCIDR)
	if err != nil {
		return nil, errCreateClusterServiceCIDR
	}

	return &domain.Cluster{
		Name:               req.Name,
		Description:        req.Description,
		Tags:               req.Tags,
		WorkspaceUUID:      workspaceUUID,
		ClusterVersionUUID: req.VersionUUID,
		PodCIDR:            podCIDRPrefix.String(),
		ServiceCIDR:        serviceCIDRPrefix.String(),
		PlanUUID:           req.PlanUUID,
		SeedClusterUUID:    uuid.Nil,
	}, nil
}

func (h *ClusterHandler) renderHeadscaleURL(cluster *domain.Cluster, region *domain.Region) (string, error) {
	return domain.RenderHeadscaleURL(cluster, region, h.headscaleDomainTemplate)
}

type joinTokenEnvelope struct {
	Version   int                `json:"version"`
	Headscale headscaleJoinToken `json:"headscale"`
	K0s       k0sJoinToken       `json:"k0s"`
}

type headscaleJoinToken struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

type k0sJoinToken struct {
	Token string `json:"token"`
}

func (e joinTokenEnvelope) Encode() (string, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(raw), nil
}

// getHeadscaleTokenName returns the standardized name for a Headscale token based on the user-provided token name.
func (h *ClusterHandler) getHeadscaleTokenName(tokenName string) string {
	return tokenName + "-headscale-token"
}

// getK0sTokenName returns the standardized name for a k0s join token based on the user-provided token name.
func (h *ClusterHandler) getK0sTokenName(tokenName string) string {
	return tokenName + "-k0s-token"
}

// extractTokenName extracts the user-provided token name from a Headscale token name.
// Returns empty string if the name doesn't match the expected format.
func (h *ClusterHandler) extractTokenName(headscaleTokenName string) string {
	suffix := "-headscale-token"
	if len(headscaleTokenName) <= len(suffix) {
		return ""
	}

	// Check if the name ends with the expected suffix
	if headscaleTokenName[len(headscaleTokenName)-len(suffix):] != suffix {
		return ""
	}

	// Return the name without the suffix
	return headscaleTokenName[:len(headscaleTokenName)-len(suffix)]
}

func (h *ClusterHandler) fetchHeadscaleToken(ctx context.Context, logger *zap.Logger, namespace, tokenName, seedSlug string, clusterUUID uuid.UUID) (string, error) {
	token, err := h.headscaleSvc.GetPreAuthKeyValue(
		ctx,
		namespace,
		tokenName,
		seedSlug,
	)
	if err == nil {
		return token, nil
	}

	if !errors.Is(err, service.ErrHeadscaleKeyNotReady) {
		logger.Error("Failed to fetch Headscale token",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("token_name", tokenName),
			zap.Error(err))

		return "", errTokenFetchFailure
	}

	logger.Warn("Headscale token not ready",
		zap.String("cluster_uuid", clusterUUID.String()),
		zap.String("token_name", tokenName))

	exists, existsErr := h.headscaleSvc.PreAuthKeyExists(
		ctx,
		namespace,
		tokenName,
		seedSlug,
	)
	if existsErr != nil {
		logger.Error("Failed to verify Headscale token existence",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("token_name", tokenName),
			zap.Error(existsErr))

		return "", errTokenVerifyFailure
	}

	if !exists {
		return "", errTokenNotFound
	}

	return "", errTokenNotReady
}

func (h *ClusterHandler) fetchK0sToken(ctx context.Context, logger *zap.Logger, namespace, tokenName, seedSlug string, clusterUUID uuid.UUID) (string, error) {
	token, err := h.k0sTokenSvc.GetJoinTokenValue(
		ctx,
		namespace,
		tokenName,
		seedSlug,
	)
	if err == nil {
		return token, nil
	}

	if !errors.Is(err, service.ErrK0sJoinTokenNotReady) {
		logger.Error("Failed to fetch k0s token",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("token_name", tokenName),
			zap.Error(err))

		return "", errTokenFetchFailure
	}

	logger.Warn("k0s token not ready",
		zap.String("cluster_uuid", clusterUUID.String()),
		zap.String("token_name", tokenName))

	exists, existsErr := h.k0sTokenSvc.JoinTokenExists(
		ctx,
		namespace,
		tokenName,
		seedSlug,
	)
	if existsErr != nil {
		logger.Error("Failed to verify k0s token existence",
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("token_name", tokenName),
			zap.Error(existsErr))

		return "", errTokenVerifyFailure
	}

	if !exists {
		return "", errTokenNotFound
	}

	return "", errTokenNotReady
}

func (h *ClusterHandler) handleFetchTokenError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errTokenNotFound):
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "join token not found"})
	case errors.Is(err, errTokenNotReady):
		c.JSON(http.StatusAccepted, MessageResponse{Message: "token not ready"})
	default:
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})
	}
}

func (h *ClusterHandler) ensureTokensDoNotExist(ctx context.Context, namespace, headscaleTokenName, k0sTokenName, seedSlug string) error {
	headscaleExists, err := h.headscaleSvc.PreAuthKeyExists(ctx, namespace, headscaleTokenName, seedSlug)
	if err != nil {
		return fmt.Errorf("failed to check Headscale token existence: %w", err)
	}

	if headscaleExists {
		return errTokenAlreadyExists
	}

	k0sExists, err := h.k0sTokenSvc.JoinTokenExists(ctx, namespace, k0sTokenName, seedSlug)
	if err != nil {
		return fmt.Errorf("failed to check k0s token existence: %w", err)
	}

	if k0sExists {
		return errTokenAlreadyExists
	}

	return nil
}

func (h *ClusterHandler) generateJoinTokens(ctx context.Context, logger *zap.Logger, cluster *domain.Cluster, namespace, headscaleTokenName, k0sTokenName, expiration string, expirationDuration time.Duration) (string, string, error) {
	const (
		reusable  = true
		ephemeral = true
	)

	headscaleSecretName, err := h.headscaleSvc.CreatePreAuthKey(
		ctx,
		cluster,
		namespace,
		headscaleTokenName,
		cluster.SeedCluster.Slug,
		expirationDuration,
		reusable,
		ephemeral,
	)
	if err != nil {
		logger.Error("Failed to create Headscale preauth key",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("namespace", namespace),
			zap.String("token_name", headscaleTokenName),
			zap.String("seed_cluster_slug", cluster.SeedCluster.Slug),
			zap.String("expiration", expiration),
			zap.Error(err))

		return "", "", errTokenCreationFailure
	}

	k0sTokenResourceName, err := h.k0sTokenSvc.CreateJoinToken(
		ctx,
		cluster,
		namespace,
		k0sTokenName,
		cluster.SeedCluster.Slug,
		expirationDuration,
	)
	if err != nil {
		logger.Error("Failed to create k0s join token",
			zap.String("cluster_uuid", cluster.UUID.String()),
			zap.String("cluster_name", cluster.Name),
			zap.String("namespace", namespace),
			zap.String("token_name", k0sTokenName),
			zap.String("seed_cluster_slug", cluster.SeedCluster.Slug),
			zap.String("expiration", expiration),
			zap.Error(err))

		cleanupErr := h.headscaleSvc.DeletePreAuthKey(
			ctx,
			namespace,
			headscaleTokenName,
			cluster.SeedCluster.Slug,
		)
		if cleanupErr != nil {
			logger.Error("Failed to cleanup Headscale token after k0s token creation failure",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("namespace", namespace),
				zap.String("token_name", headscaleTokenName),
				zap.Error(cleanupErr))
		} else {
			logger.Info("Successfully cleaned up Headscale token after k0s token creation failure",
				zap.String("cluster_uuid", cluster.UUID.String()),
				zap.String("namespace", namespace),
				zap.String("token_name", headscaleTokenName))
		}

		return "", "", errTokenCreationFailure
	}

	return headscaleSecretName, k0sTokenResourceName, nil
}
