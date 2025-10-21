package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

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

// GetSelf handles GET /user and returns the authenticated user's profile.
func (h *UserHandler) GetSelf(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	userUUID, err := getUserUUIDFromContext(c)
	if err != nil {
		logger.Warn("User UUID not available in context", zap.Error(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})

		return
	}

	logger.Debug("Processing get self request", zap.String("user_uuid", userUUID.String()))

	user, err := h.userService.GetByUUID(c.Request.Context(), userUUID)
	if err != nil {
		logger.Error("Get user failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user"})

		return
	}

	logger.Info("Get user successful", zap.String("user_uuid", userUUID.String()))
	c.JSON(http.StatusOK, gin.H{
		"first_name":    user.FirstName,
		"last_name":     user.LastName,
		"email_address": user.Email,
	})
}
