package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

type RegionHandler struct {
	regionService *service.RegionService
	logger        *zap.Logger
}

func NewRegionHandler(regionService *service.RegionService, logger *zap.Logger) *RegionHandler {
	return &RegionHandler{
		regionService: regionService,
		logger:        logger,
	}
}

func (h *RegionHandler) ListRegions(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	// Parse query parameters
	limit := 100 // default limit

	if limitStr := c.Query("limit"); limitStr != "" {
		parsed, err := strconv.Atoi(limitStr)
		if err == nil && parsed > 0 && parsed <= 1000 {
			limit = parsed
		}
	}

	offset := 0 // default offset

	if offsetStr := c.Query("offset"); offsetStr != "" {
		parsed, err := strconv.Atoi(offsetStr)
		if err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Parse enabled filter (optional tribool)
	var enabled *bool

	if enabledStr := c.Query("enabled"); enabledStr != "" {
		switch enabledStr {
		case "true":
			val := true
			enabled = &val
		case "false":
			val := false
			enabled = &val
		}
		// If not "true" or "false", keep as nil (list all)
	}

	logger.Debug("Processing list regions request",
		zap.Int("limit", limit),
		zap.Int("offset", offset),
		zap.Any("enabled", enabled))

	regions, err := h.regionService.ListRegions(c.Request.Context(), limit, offset, enabled)
	if err != nil {
		logger.Error("List regions failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})

		return
	}

	logger.Info("Regions listed successfully", zap.Int("count", len(regions)))

	// Format response
	response := make([]gin.H, 0, len(regions))
	for _, region := range regions {
		response = append(response, gin.H{
			"uuid":        region.UUID,
			"slug":        region.Slug,
			"name":        region.Name,
			"location":    region.Location,
			"region_area": region.RegionArea,
			"enabled":     region.Enabled,
			"created_at":  region.CreatedAt,
			"updated_at":  region.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"regions": response})
}
