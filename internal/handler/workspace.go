package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

// CreateWorkspaceRequest represents the create workspace request payload.
// @Description Create workspace request.
type CreateWorkspaceRequest struct {
	Name        string `binding:"required,max=255" example:"My Workspace"                      json:"name"`
	Description string `binding:"max=1000"         example:"Development workspace for my team" json:"description"`
}

// WorkspaceResponse represents a single workspace in responses.
// @Description Workspace information.
type WorkspaceResponse struct {
	UUID        uuid.UUID `example:"550e8400-e29b-41d4-a716-446655440000" json:"uuid"`
	Name        string    `example:"My Workspace"                         json:"name"`
	Description string    `example:"Development workspace for my team"    json:"description"`
	CreatedAt   time.Time `example:"2024-01-15T10:30:00Z"                 json:"created_at"`
	UpdatedAt   time.Time `example:"2024-01-15T10:30:00Z"                 json:"updated_at"`
}

// ListWorkspacesResponse represents the list workspaces response.
// @Description List of workspaces.
type ListWorkspacesResponse struct {
	Workspaces []WorkspaceResponse `json:"workspaces"`
}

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

// CreateWorkspace godoc
// @Summary      Create a new workspace
// @Description  Create a new workspace for the authenticated user
// @Tags         Workspaces
// @Accept       json
// @Produce      json
// @Param        request  body      CreateWorkspaceRequest  true  "Workspace details"
// @Success      201      {object}  WorkspaceResponse
// @Failure      400      {object}  ValidationErrorsResponse
// @Failure      401      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces [post]
func (h *WorkspaceHandler) CreateWorkspace(c *gin.Context) {
	requestID := c.GetString("request_id")

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		h.logger.Error("Failed to load user UUID from context",
			zap.String("request_id", requestID),
			zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger := h.logger.With(
		zap.String("request_id", requestID),
		zap.String("user_uuid", userUUID.String()))

	var req CreateWorkspaceRequest

	err = c.ShouldBindJSON(&req)
	if err != nil {
		logger.Debug("Invalid create workspace request", zap.Error(err))

		errs := SanitizeValidationErrors(err, req)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, ValidationErrorsResponse{Errors: toSwaggerValidationErrors(errs)})

			return
		}

		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid request"})

		return
	}

	logger.Debug("Processing create workspace request",
		zap.String("name", req.Name))

	workspace, err := h.workspaceService.CreateWorkspace(c.Request.Context(), userUUID, req.Name, req.Description)
	if err != nil {
		logger.Error("Create workspace failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Workspace created successfully",
		zap.String("workspace_uuid", workspace.UUID.String()),
		zap.String("name", workspace.Name))
	c.JSON(http.StatusCreated, WorkspaceResponse{
		UUID:        workspace.UUID,
		Name:        workspace.Name,
		Description: workspace.Description,
		CreatedAt:   workspace.CreatedAt,
		UpdatedAt:   workspace.UpdatedAt,
	})
}

// ListWorkspaces godoc
// @Summary      List user workspaces
// @Description  Returns all workspaces the authenticated user belongs to
// @Tags         Workspaces
// @Produce      json
// @Success      200  {object}  ListWorkspacesResponse
// @Failure      401  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /workspaces [get]
func (h *WorkspaceHandler) ListWorkspaces(c *gin.Context) {
	requestID := c.GetString("request_id")

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		h.logger.Error("Failed to load user UUID from context",
			zap.String("request_id", requestID),
			zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger := h.logger.With(
		zap.String("request_id", requestID),
		zap.String("user_uuid", userUUID.String()))

	logger.Debug("Processing list workspaces request")

	workspaces, err := h.workspaceService.ListUserWorkspaces(c.Request.Context(), userUUID)
	if err != nil {
		logger.Error("List workspaces failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Workspaces listed successfully",
		zap.Int("count", len(workspaces)))

	// Format response
	response := make([]WorkspaceResponse, 0, len(workspaces))
	for _, ws := range workspaces {
		response = append(response, WorkspaceResponse{
			UUID:        ws.UUID,
			Name:        ws.Name,
			Description: ws.Description,
			CreatedAt:   ws.CreatedAt,
			UpdatedAt:   ws.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, ListWorkspacesResponse{Workspaces: response})
}
