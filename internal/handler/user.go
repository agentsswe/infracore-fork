package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

// UserResponse represents a user profile response.
// @Description User profile information.
type UserResponse struct {
	FirstName    string `example:"John"             json:"first_name"`
	LastName     string `example:"Doe"              json:"last_name"`
	EmailAddress string `example:"user@example.com" json:"email_address"`
}

type UserHandler struct {
	userService *service.UserService
	logger      *zap.Logger
}

func NewUserHandler(userService *service.UserService, logger *zap.Logger) *UserHandler {
	return &UserHandler{
		userService: userService,
		logger:      logger,
	}
}

// GetSelf godoc
// @Summary      Get current user profile
// @Description  Returns the authenticated user's profile information
// @Tags         User
// @Produce      json
// @Success      200  {object}  UserResponse
// @Failure      401  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /user [get]
func (h *UserHandler) GetSelf(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Warn("User UUID not available in context", zap.Error(err))
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "Unauthorized"})

		return
	}

	logger.Debug("Processing get self request", zap.String("user_uuid", userUUID.String()))

	user, err := h.userService.GetByUUID(c.Request.Context(), userUUID)
	if err != nil {
		logger.Error("Get user failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "Failed to fetch user"})

		return
	}

	logger.Info("Get user successful", zap.String("user_uuid", userUUID.String()))
	c.JSON(http.StatusOK, UserResponse{
		FirstName:    user.FirstName,
		LastName:     user.LastName,
		EmailAddress: user.Email,
	})
}
