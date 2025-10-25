package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

type WorkspaceHandler struct {
	workspaceService *service.WorkspaceService
	logger           *zap.Logger
}

func NewWorkspaceHandler(workspaceService *service.WorkspaceService, logger *zap.Logger) *WorkspaceHandler {
	return &WorkspaceHandler{
		workspaceService: workspaceService,
		logger:           logger,
	}
}

type createWorkspaceRequest struct {
	Name        string `binding:"required,max=255" json:"name"`
	Description string `binding:"max=1000"         json:"description"`
}

func (h *WorkspaceHandler) CreateWorkspace(c *gin.Context) {
	requestID := c.GetString("request_id")

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		h.logger.Error("Failed to load user UUID from context",
			zap.String("request_id", requestID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})

		return
	}

	logger := h.logger.With(
		zap.String("request_id", requestID),
		zap.String("user_uuid", userUUID.String()))

	var req createWorkspaceRequest

	err = c.ShouldBindJSON(&req)
	if err != nil {
		logger.Debug("Invalid create workspace request", zap.Error(err))

		errs := SanitizeValidationErrors(err, req)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"errors": errs})

			return
		}

		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})

		return
	}

	logger.Debug("Processing create workspace request",
		zap.String("name", req.Name))

	workspace, err := h.workspaceService.CreateWorkspace(c.Request.Context(), userUUID, req.Name, req.Description)
	if err != nil {
		logger.Error("Create workspace failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})

		return
	}

	logger.Info("Workspace created successfully",
		zap.String("workspace_uuid", workspace.UUID.String()),
		zap.String("name", workspace.Name))
	c.JSON(http.StatusCreated, gin.H{
		"uuid":        workspace.UUID,
		"name":        workspace.Name,
		"description": workspace.Description,
		"created_at":  workspace.CreatedAt,
		"updated_at":  workspace.UpdatedAt,
	})
}

func (h *WorkspaceHandler) ListWorkspaces(c *gin.Context) {
	requestID := c.GetString("request_id")

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		h.logger.Error("Failed to load user UUID from context",
			zap.String("request_id", requestID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})

		return
	}

	logger := h.logger.With(
		zap.String("request_id", requestID),
		zap.String("user_uuid", userUUID.String()))

	logger.Debug("Processing list workspaces request")

	workspaces, err := h.workspaceService.ListUserWorkspaces(c.Request.Context(), userUUID)
	if err != nil {
		logger.Error("List workspaces failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})

		return
	}

	logger.Info("Workspaces listed successfully",
		zap.Int("count", len(workspaces)))

	// Format response
	response := make([]gin.H, 0, len(workspaces))
	for _, ws := range workspaces {
		response = append(response, gin.H{
			"uuid":        ws.UUID,
			"name":        ws.Name,
			"description": ws.Description,
			"created_at":  ws.CreatedAt,
			"updated_at":  ws.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"workspaces": response})
}
