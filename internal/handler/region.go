package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

// RegionResponse represents a region in responses.
// @Description Region information.
type RegionResponse struct {
	UUID       uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"uuid"`
	Slug       string    `example:"us-east-1"                            json:"slug"`
	Name       string    `example:"US East (N. Virginia)"                json:"name"`
	Location   string    `example:"Virginia, USA"                        json:"location"`
	RegionArea string    `example:"North America"                        json:"region_area"`
	Enabled    bool      `example:"true"                                 json:"enabled"`
	CreatedAt  time.Time `example:"2024-01-15T10:30:00Z"                 json:"created_at"`
	UpdatedAt  time.Time `example:"2024-01-15T10:30:00Z"                 json:"updated_at"`
}

// ListRegionsResponse represents the list regions response.
// @Description List of regions.
type ListRegionsResponse struct {
	Regions []RegionResponse `json:"regions"`
}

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

// ListRegions godoc
// @Summary      List regions
// @Description  Returns available regions for cluster deployment
// @Tags         Regions
// @Produce      json
// @Param        limit    query     int      false  "Maximum number of results (default 100, max 1000)"
// @Param        offset   query     int      false  "Offset for pagination (default 0)"
// @Param        enabled  query     boolean  false  "Filter by enabled status (true/false)"
// @Success      200      {object}  ListRegionsResponse
// @Failure      401      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /regions [get]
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
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Regions listed successfully", zap.Int("count", len(regions)))

	// Format response
	response := make([]RegionResponse, 0, len(regions))
	for _, region := range regions {
		response = append(response, RegionResponse{
			UUID:       region.UUID,
			Slug:       region.Slug,
			Name:       region.Name,
			Location:   region.Location,
			RegionArea: region.RegionArea,
			Enabled:    region.Enabled,
			CreatedAt:  region.CreatedAt,
			UpdatedAt:  region.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, ListRegionsResponse{Regions: response})
}
