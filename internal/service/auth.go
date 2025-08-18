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
	jwtSecret     string
	jwtExpiry     time.Duration
	refreshExpiry time.Duration
	validator     *validator.Validate
	logger        *zap.Logger
}

func NewAuthService(userRepo domain.UserRepository, jwtSecret string, jwtExpiry time.Duration, refreshExpiry time.Duration, validator *validator.Validate, logger *zap.Logger) *AuthService {
	return &AuthService{
		userRepo:      userRepo,
		jwtSecret:     jwtSecret,
		jwtExpiry:     jwtExpiry,
		refreshExpiry: refreshExpiry,
		validator:     validator,
		logger:        logger,
	}
}

func (s *AuthService) SignUp(ctx context.Context, username, email, password, firstName, lastName string) error {
	user := &domain.User{
		Username:  username,
		Email:     email,
		Password:  password,
		FirstName: firstName,
		LastName:  lastName,
	}
	s.logger.Debug("Validating signup request",
		zap.String("username", username),
		zap.String("email", email))
	if err := s.validator.Struct(user); err != nil {
		s.logger.Warn("Validation failed for signup",
			zap.String("username", username),
			zap.Error(err))
		return err
	}

	hashedPass, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("Failed to hash password",
			zap.String("username", username),
			zap.Error(err))
		return err
	}

	user.Password = string(hashedPass)
	if err := s.userRepo.Create(ctx, user); err != nil {
		s.logger.Error("Failed to create user in repository",
			zap.String("username", username),
			zap.Error(err))
		return err
	}
	s.logger.Info("User signed up successfully",
		zap.String("username", username))
	return nil
}

func (s *AuthService) Login(ctx context.Context, username, password string) (string, string, error) {
	s.logger.Debug("Processing login request", zap.String("username", username))
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil {
		s.logger.Warn("Login failed: user not found",
			zap.String("username", username),
			zap.Error(err))
		return "", "", err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		s.logger.Warn("Login failed: invalid credentials",
			zap.String("username", username))
		return "", "", errors.New("invalid credentials")
	}

	accessToken, err := s.generateAccessToken(user.ID)
	if err != nil {
		s.logger.Error("Failed to generate access token",
			zap.String("username", username),
			zap.Error(err))
		return "", "", err
	}

	refreshToken, err := s.generateRefreshToken(ctx, user.ID)
	if err != nil {
		s.logger.Error("Failed to generate refresh token",
			zap.String("username", username),
			zap.Error(err))
		return "", "", err
	}

	s.logger.Info("User logged in successfully",
		zap.String("username", username),
		zap.Int64("user_id", user.ID))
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
			zap.Int64("user_id", token.UserID))
		return "", errors.New("refresh token expired")
	}

	accessToken, err := s.generateAccessToken(token.UserID)
	if err != nil {
		s.logger.Error("Failed to generate new access token",
			zap.String("token", refreshToken),
			zap.Int64("user_id", token.UserID),
			zap.Error(err))
		return "", err
	}

	s.logger.Info("Access token refreshed successfully",
		zap.String("token", refreshToken),
		zap.Int64("user_id", token.UserID))
	return accessToken, nil
}

func (s *AuthService) generateAccessToken(userID int64) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(s.jwtExpiry).Unix(),
	})
	return token.SignedString([]byte(s.jwtSecret))
}

func (s *AuthService) generateRefreshToken(ctx context.Context, userID int64) (string, error) {
	token := uuid.New().String()
	expiresAt := time.Now().Add(s.refreshExpiry)
	refreshToken := &domain.RefreshToken{
		Token:     token,
		UserID:    userID,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
	}
	if err := s.userRepo.CreateRefreshToken(ctx, refreshToken); err != nil {
		return "", err
	}
	return token, nil
}
