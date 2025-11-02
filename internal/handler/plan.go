package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

type PlanHandler struct {
	planService *service.PlanService
	logger      *zap.Logger
}

func NewPlanHandler(planService *service.PlanService, logger *zap.Logger) *PlanHandler {
	return &PlanHandler{
		planService: planService,
		logger:      logger,
	}
}

func (h *PlanHandler) ListPlans(c *gin.Context) {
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

	logger.Debug("Processing list plans request",
		zap.Int("limit", limit),
		zap.Int("offset", offset))

	plans, err := h.planService.ListPlans(c.Request.Context(), limit, offset)
	if err != nil {
		logger.Error("List plans failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})

		return
	}

	logger.Info("Plans listed successfully", zap.Int("count", len(plans)))

	// Format response
	response := make([]gin.H, 0, len(plans))
	for _, plan := range plans {
		response = append(response, gin.H{
			"uuid":        plan.UUID,
			"name":        plan.Name,
			"description": plan.Description,
			"cpu":         plan.CPU,
			"ram":         plan.RAM,
			"storage":     plan.Storage,
			"replicas":    plan.Replicas,
			"price":       plan.Price,
			"created_at":  plan.CreatedAt,
			"updated_at":  plan.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"plans": response})
}

