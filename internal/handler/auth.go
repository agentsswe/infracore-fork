package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

type AuthHandler struct {
	authService *service.AuthService
	logger      *zap.Logger
}

func NewAuthHandler(authService *service.AuthService, logger *zap.Logger) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		logger:      logger,
	}
}

type signUpRequest struct {
	Username  string `json:"username" binding:"required,alphanum,max=50"`
	Email     string `json:"email" binding:"required,email,max=255"`
	Password  string `json:"password" binding:"required,min=8"`
	FirstName string `json:"first_name" binding:"required,max=50"`
	LastName  string `json:"last_name" binding:"required,max=50"`
}

func (h *AuthHandler) SignUp(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	var req signUpRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Debug("Invalid signup request", zap.Error(err))
		errs := SanitizeValidationErrors(err, req)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"errors": errs})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	logger.Debug("Processing signup request",
		zap.String("username", req.Username),
		zap.String("email", req.Email))
	if err := h.authService.SignUp(c.Request.Context(), req.Username, req.Email, req.Password, req.FirstName, req.LastName); err != nil {
		logger.Error("Signup failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	logger.Info("Signup successful", zap.String("username", req.Username))
	c.JSON(http.StatusCreated, gin.H{"message": "User created"})
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Debug("Invalid login request", zap.Error(err))
		validationErrors := SanitizeValidationErrors(err, req)
		if len(validationErrors) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"errors": validationErrors})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	logger.Debug("Processing login request", zap.String("username", req.Username))
	accessToken, refreshToken, err := h.authService.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		logger.Warn("Login failed", zap.Error(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	logger.Info("Login successful", zap.String("username", req.Username))
	c.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	})
}

type refreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

func (h *AuthHandler) RefreshToken(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	var req refreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Debug("Invalid refresh token request", zap.Error(err))
		validationErrors := SanitizeValidationErrors(err, req)
		if len(validationErrors) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"errors": validationErrors})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	logger.Debug("Processing refresh token request", zap.String("token", req.RefreshToken))
	accessToken, err := h.authService.RefreshToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		logger.Warn("Refresh token failed", zap.Error(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	logger.Info("Refresh token successful")
	c.JSON(http.StatusOK, gin.H{"access_token": accessToken})
}
