package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

type UserService struct {
	userRepo domain.UserRepository
	logger   *zap.Logger
}

func NewUserService(userRepo domain.UserRepository, logger *zap.Logger) *UserService {
	return &UserService{userRepo: userRepo, logger: logger}
}

func (s *UserService) GetByUUID(ctx context.Context, userUUID uuid.UUID) (*domain.User, error) {
	s.logger.Debug("Fetching user by uuid", zap.String("user_uuid", userUUID.String()))

	user, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil {
		s.logger.Error("Failed to fetch user by uuid",
			zap.String("user_uuid", userUUID.String()),
			zap.Error(err))

		return nil, err
	}

	s.logger.Info("User fetched successfully",
		zap.String("user_uuid", userUUID.String()),
		zap.String("email", user.Email))

	return user, nil
}
