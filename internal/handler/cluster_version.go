package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

// ClusterVersionResponse represents a cluster version in responses.
// @Description Cluster version information.
type ClusterVersionResponse struct {
	UUID      uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"uuid"`
	Name      string    `example:"1.29.0"                               json:"name"`
	Available bool      `example:"true"                                 json:"available"`
	CreatedAt time.Time `example:"2024-01-15T10:30:00Z"                 json:"created_at"`
	UpdatedAt time.Time `example:"2024-01-15T10:30:00Z"                 json:"updated_at"`
}

// ListClusterVersionsResponse represents the list cluster versions response.
// @Description List of cluster versions.
type ListClusterVersionsResponse struct {
	ClusterVersions []ClusterVersionResponse `json:"cluster_versions"`
}

type ClusterVersionHandler struct {
	versionService *service.ClusterVersionService
	logger         *zap.Logger
}

func NewClusterVersionHandler(versionService *service.ClusterVersionService, logger *zap.Logger) *ClusterVersionHandler {
	return &ClusterVersionHandler{
		versionService: versionService,
		logger:         logger,
	}
}

// ListVersions godoc
// @Summary      List cluster versions
// @Description  Returns available Kubernetes versions for cluster creation
// @Tags         Versions
// @Produce      json
// @Param        available  query     boolean  false  "Filter by availability (true/false)"
// @Success      200        {object}  ListClusterVersionsResponse
// @Failure      401        {object}  ErrorResponse
// @Failure      500        {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /cluster/versions [get]
func (h *ClusterVersionHandler) ListVersions(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	// Parse query parameters
	var available *bool

	if availableStr := c.Query("available"); availableStr != "" {
		switch availableStr {
		case "true":
			val := true
			available = &val
		case "false":
			val := false
			available = &val
		}
		// If not "true" or "false", keep as nil (list all)
	}

	logger.Debug("Processing list cluster versions request",
		zap.Any("available", available))

	versions, err := h.versionService.ListVersions(c.Request.Context(), available)
	if err != nil {
		logger.Error("List cluster versions failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Cluster versions listed successfully", zap.Int("count", len(versions)))

	// Format response
	response := make([]ClusterVersionResponse, 0, len(versions))
	for _, version := range versions {
		response = append(response, ClusterVersionResponse{
			UUID:      version.UUID,
			Name:      version.Name,
			Available: version.Available,
			CreatedAt: version.CreatedAt,
			UpdatedAt: version.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, ListClusterVersionsResponse{ClusterVersions: response})
}
