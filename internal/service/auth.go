package service

import (
	"context"
	"errors"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	userRepo      domain.UserRepository
	workspaceRepo domain.WorkspaceRepository
	jwtSecret     string
	jwtExpiry     time.Duration
	refreshExpiry time.Duration
	validator     *validator.Validate
	logger        *zap.Logger
}

func NewAuthService(userRepo domain.UserRepository, workspaceRepo domain.WorkspaceRepository, jwtSecret string, jwtExpiry time.Duration, refreshExpiry time.Duration, validator *validator.Validate, logger *zap.Logger) *AuthService {
	return &AuthService{
		userRepo:      userRepo,
		workspaceRepo: workspaceRepo,
		jwtSecret:     jwtSecret,
		jwtExpiry:     jwtExpiry,
		refreshExpiry: refreshExpiry,
		validator:     validator,
		logger:        logger,
	}
}

func (s *AuthService) SignUp(ctx context.Context, email, password, firstName, lastName string) error {
	user := &domain.User{
		Email:     email,
		Password:  password,
		FirstName: firstName,
		LastName:  lastName,
	}
	s.logger.Debug("Validating signup request",
		zap.String("email", email))
	if err := s.validator.Struct(user); err != nil {
		s.logger.Warn("Validation failed for signup",
			zap.String("email", email),
			zap.Error(err))
		return err
	}

	hashedPass, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("Failed to hash password",
			zap.String("email", email),
			zap.Error(err))
		return err
	}

	user.Password = string(hashedPass)
	if err := s.userRepo.Create(ctx, user); err != nil {
		s.logger.Error("Failed to create user in repository",
			zap.String("email", email),
			zap.Error(err))
		return err
	}

	// Create default workspace for the user
	workspace := &domain.Workspace{
		Name:        "Default Workspace",
		Description: "Your default workspace",
	}
	if err := s.workspaceRepo.Create(ctx, workspace); err != nil {
		s.logger.Error("Failed to create default workspace",
			zap.String("email", email),
			zap.String("user_uuid", user.UUID.String()),
			zap.Error(err))
		return err
	}
	s.logger.Info("Default workspace created",
		zap.String("email", email),
		zap.String("workspace_uuid", workspace.UUID.String()))

	// Assign workspace to user
	if err := s.userRepo.AddWorkspace(ctx, user.UUID, workspace.UUID); err != nil {
		s.logger.Error("Failed to assign workspace to user",
			zap.String("email", email),
			zap.String("user_uuid", user.UUID.String()),
			zap.String("workspace_uuid", workspace.UUID.String()),
			zap.Error(err))
		return err
	}

	s.logger.Info("User signed up successfully with default workspace",
		zap.String("email", email),
		zap.String("user_uuid", user.UUID.String()),
		zap.String("workspace_uuid", workspace.UUID.String()))
	return nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (string, string, error) {
	s.logger.Debug("Processing login request", zap.String("email", email))
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		s.logger.Warn("Login failed: user not found",
			zap.String("email", email),
			zap.Error(err))
		return "", "", err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		s.logger.Warn("Login failed: invalid credentials",
			zap.String("email", email))
		return "", "", err
	}

	accessToken, err := s.generateAccessToken(user.UUID)
	if err != nil {
		s.logger.Error("Failed to generate access token",
			zap.String("email", email),
			zap.Error(err))
		return "", "", err
	}

	refreshToken, err := s.generateRefreshToken(ctx, user.UUID)
	if err != nil {
		s.logger.Error("Failed to generate refresh token",
			zap.String("email", email),
			zap.Error(err))
		return "", "", err
	}

	s.logger.Info("User logged in successfully",
		zap.String("email", email),
		zap.String("user_uuid", user.UUID.String()))
	return accessToken, refreshToken, nil
}

func (s *AuthService) RefreshToken(ctx context.Context, refreshToken string) (string, error) {
	s.logger.Debug("Processing refresh token request", zap.String("token", refreshToken))
	token, err := s.userRepo.FindRefreshToken(ctx, refreshToken)
	if err != nil {
		s.logger.Warn("Refresh token invalid or not found",
			zap.String("token", refreshToken),
			zap.Error(err))
		return "", err
	}

	if time.Now().After(token.ExpiresAt) {
		s.logger.Warn("Refresh token expired",
			zap.String("token", refreshToken),
			zap.String("user_uuid", token.UserUUID.String()))
		return "", errors.New("refresh token expired")
	}

	accessToken, err := s.generateAccessToken(token.UserUUID)
	if err != nil {
		s.logger.Error("Failed to generate new access token",
			zap.String("token", refreshToken),
			zap.String("user_uuid", token.UserUUID.String()),
			zap.Error(err))
		return "", err
	}

	s.logger.Info("Access token refreshed successfully",
		zap.String("token", refreshToken),
		zap.String("user_uuid", token.UserUUID.String()))
	return accessToken, nil
}

func (s *AuthService) generateAccessToken(userUUID uuid.UUID) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_uuid": userUUID.String(),
		"exp":       time.Now().Add(s.jwtExpiry).Unix(),
	})
	return token.SignedString([]byte(s.jwtSecret))
}

func (s *AuthService) generateRefreshToken(ctx context.Context, userUUID uuid.UUID) (string, error) {
	token := uuid.New().String()
	expiresAt := time.Now().Add(s.refreshExpiry)
	refreshToken := &domain.RefreshToken{
		Token:     token,
		UserUUID:  userUUID,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
	}
	if err := s.userRepo.CreateRefreshToken(ctx, refreshToken); err != nil {
		return "", err
	}
	return token, nil
}

func (s *AuthService) GetProfile(ctx context.Context, userUUID uuid.UUID) (*domain.User, error) {
	s.logger.Debug("Fetching user profile", zap.String("user_uuid", userUUID.String()))
	user, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil {
		s.logger.Error("Failed to fetch user profile",
			zap.String("user_uuid", userUUID.String()),
			zap.Error(err))
		return nil, err
	}

	s.logger.Info("User profile fetched successfully",
		zap.String("user_uuid", userUUID.String()),
		zap.String("email", user.Email))
	return user, nil
}
