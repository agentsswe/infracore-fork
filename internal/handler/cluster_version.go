package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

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
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})

		return
	}

	logger.Info("Cluster versions listed successfully", zap.Int("count", len(versions)))

	// Format response
	response := make([]gin.H, 0, len(versions))
	for _, version := range versions {
		response = append(response, gin.H{
			"uuid":       version.UUID,
			"name":       version.Name,
			"available":  version.Available,
			"created_at": version.CreatedAt,
			"updated_at": version.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"cluster_versions": response})
}

