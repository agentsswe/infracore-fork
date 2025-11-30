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

// PlanResponse represents a cluster plan in responses.
// @Description Cluster plan information.
type PlanResponse struct {
	UUID        uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"uuid"`
	Name        string    `example:"starter"                              json:"name"`
	Description string    `example:"Starter plan with 2 vCPU and 4GB RAM" json:"description"`
	CPU         uint64    `example:"2"                                    json:"cpu"`
	RAM         uint64    `example:"4096"                                 json:"ram"`
	Storage     uint64    `example:"50"                                   json:"storage"`
	Replicas    int32     `example:"1"                                    json:"replicas"`
	Price       float64   `example:"29.99"                                json:"price"`
	CreatedAt   time.Time `example:"2024-01-15T10:30:00Z"                 json:"created_at"`
	UpdatedAt   time.Time `example:"2024-01-15T10:30:00Z"                 json:"updated_at"`
}

// ListPlansResponse represents the list plans response.
// @Description List of cluster plans.
type ListPlansResponse struct {
	Plans []PlanResponse `json:"plans"`
}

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

// ListPlans godoc
// @Summary      List cluster plans
// @Description  Returns available cluster plans with CPU, RAM, storage, and pricing information
// @Tags         Plans
// @Produce      json
// @Param        limit   query     int  false  "Maximum number of results (default 100, max 1000)"
// @Param        offset  query     int  false  "Offset for pagination (default 0)"
// @Success      200     {object}  ListPlansResponse
// @Failure      401     {object}  ErrorResponse
// @Failure      500     {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /cluster/plans [get]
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
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Plans listed successfully", zap.Int("count", len(plans)))

	// Format response
	response := make([]PlanResponse, 0, len(plans))
	for _, plan := range plans {
		response = append(response, PlanResponse{
			UUID:        plan.UUID,
			Name:        plan.Name,
			Description: plan.Description,
			CPU:         plan.CPU,
			RAM:         plan.RAM,
			Storage:     plan.Storage,
			Replicas:    plan.Replicas,
			Price:       plan.Price,
			CreatedAt:   plan.CreatedAt,
			UpdatedAt:   plan.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, ListPlansResponse{Plans: response})
}
