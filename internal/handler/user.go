package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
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

	userUUID, exists := c.Get("user_uuid")
	if !exists {
		logger.Warn("User UUID not found in context")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})

		return
	}

	userUUIDStr, ok := userUUID.(string)
	if !ok {
		logger.Warn("User UUID is not a string")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})

		return
	}

	userUUIDParsed, err := uuid.Parse(userUUIDStr)
	if err != nil {
		logger.Warn("Invalid user UUID format")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})

		return
	}

	logger.Debug("Processing get self request", zap.String("user_uuid", userUUIDStr))

	user, err := h.userService.GetByUUID(c.Request.Context(), userUUIDParsed)
	if err != nil {
		logger.Error("Get user failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user"})

		return
	}

	logger.Info("Get user successful", zap.String("user_uuid", userUUIDStr))
	c.JSON(http.StatusOK, gin.H{
		"first_name":    user.FirstName,
		"last_name":     user.LastName,
		"email_address": user.Email,
	})
}
