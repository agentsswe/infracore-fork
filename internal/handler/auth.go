package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

// SignUpRequest represents the signup request payload.
// @Description User registration request.
type SignUpRequest struct {
	Email     string `binding:"required,email,max=255" example:"user@example.com"  json:"email"`
	Password  string `binding:"required,min=8"         example:"securepassword123" json:"password"`
	FirstName string `binding:"required,max=50"        example:"John"              json:"first_name"`
	LastName  string `binding:"required,max=50"        example:"Doe"               json:"last_name"`
}

// LoginRequest represents the login request payload.
// @Description User login request.
type LoginRequest struct {
	Email    string `binding:"required,email" example:"user@example.com"  json:"email"`
	Password string `binding:"required"       example:"securepassword123" json:"password"`
}

// LoginResponse represents the login response payload.
// @Description Login response with JWT tokens.
type LoginResponse struct {
	AccessToken  string `example:"eyJhbGciOiJIUzI1NiIs..." json:"access_token"`
	RefreshToken string `example:"eyJhbGciOiJIUzI1NiIs..." json:"refresh_token"`
}

// RefreshTokenRequest represents the refresh token request payload.
// @Description Refresh token request.
type RefreshTokenRequest struct {
	RefreshToken string `binding:"required" example:"eyJhbGciOiJIUzI1NiIs..." json:"refresh_token"`
}

// RefreshTokenResponse represents the refresh token response payload.
// @Description Refresh token response with new access token.
type RefreshTokenResponse struct {
	AccessToken string `example:"eyJhbGciOiJIUzI1NiIs..." json:"access_token"`
}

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

// SignUp godoc
// @Summary      Create a new user account
// @Description  Register a new user with email, password, and profile information
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      SignUpRequest  true  "User registration details"
// @Success      201      {object}  MessageResponse
// @Failure      400      {object}  ValidationErrorsResponse
// @Failure      409      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /signup [post]
func (h *AuthHandler) SignUp(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	var req SignUpRequest

	err := c.ShouldBindJSON(&req)
	if err != nil {
		logger.Debug("Invalid signup request", zap.Error(err))

		errs := SanitizeValidationErrors(err, req)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, ValidationErrorsResponse{Errors: toSwaggerValidationErrors(errs)})

			return
		}

		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid request"})

		return
	}

	logger.Debug("Processing signup request",
		zap.String("email", req.Email))

	err = h.authService.SignUp(c.Request.Context(), req.Email, req.Password, req.FirstName, req.LastName)
	if err != nil {
		logger.Error("Signup failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Signup successful", zap.String("email", req.Email))
	c.JSON(http.StatusCreated, MessageResponse{Message: "User created"})
}

// Login godoc
// @Summary      Sign in with email and password
// @Description  Authenticate user and return JWT access and refresh tokens
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      LoginRequest  true  "Login credentials"
// @Success      200      {object}  LoginResponse
// @Failure      400      {object}  ValidationErrorsResponse
// @Failure      401      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	var req LoginRequest

	err := c.ShouldBindJSON(&req)
	if err != nil {
		logger.Debug("Invalid login request", zap.Error(err))

		validationErrors := SanitizeValidationErrors(err, req)
		if len(validationErrors) > 0 {
			c.JSON(http.StatusBadRequest, ValidationErrorsResponse{Errors: toSwaggerValidationErrors(validationErrors)})

			return
		}

		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid request"})

		return
	}

	logger.Debug("Processing login request", zap.String("email", req.Email))

	accessToken, refreshToken, err := h.authService.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		logger.Warn("Login failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Login successful", zap.String("email", req.Email))
	c.JSON(http.StatusOK, LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	})
}

// RefreshToken godoc
// @Summary      Refresh access token
// @Description  Exchange a valid refresh token for a new access token
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      RefreshTokenRequest  true  "Refresh token"
// @Success      200      {object}  RefreshTokenResponse
// @Failure      400      {object}  ValidationErrorsResponse
// @Failure      401      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Security     BearerAuth
// @Router       /refresh-token [post]
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	requestID := c.GetString("request_id")
	logger := h.logger.With(zap.String("request_id", requestID))

	var req RefreshTokenRequest

	err := c.ShouldBindJSON(&req)
	if err != nil {
		logger.Debug("Invalid refresh token request", zap.Error(err))

		validationErrors := SanitizeValidationErrors(err, req)
		if len(validationErrors) > 0 {
			c.JSON(http.StatusBadRequest, ValidationErrorsResponse{Errors: toSwaggerValidationErrors(validationErrors)})

			return
		}

		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid request"})

		return
	}

	logger.Debug("Processing refresh token request", zap.String("token", req.RefreshToken))

	accessToken, err := h.authService.RefreshToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		logger.Warn("Refresh token failed", zap.Error(err))
		apiErr := SanitizeError(err)
		c.JSON(apiErr.Status, ErrorResponse{Error: apiErr.Message})

		return
	}

	logger.Info("Refresh token successful")
	c.JSON(http.StatusOK, RefreshTokenResponse{AccessToken: accessToken})
}
