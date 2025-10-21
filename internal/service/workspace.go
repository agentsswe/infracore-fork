package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

type WorkspaceService struct {
	workspaceRepo domain.WorkspaceRepository
	userRepo      domain.UserRepository
	logger        *zap.Logger
}

func NewWorkspaceService(workspaceRepo domain.WorkspaceRepository, userRepo domain.UserRepository, logger *zap.Logger) *WorkspaceService {
	return &WorkspaceService{
		workspaceRepo: workspaceRepo,
		userRepo:      userRepo,
		logger:        logger,
	}
}

func (s *WorkspaceService) CreateWorkspace(ctx context.Context, userUUID uuid.UUID, name, description string) (*domain.Workspace, error) {
	workspace := &domain.Workspace{
		Name:        name,
		Description: description,
	}

	s.logger.Debug("Creating workspace",
		zap.String("user_uuid", userUUID.String()),
		zap.String("name", name))

	err := s.workspaceRepo.Create(ctx, workspace)
	if err != nil {
		s.logger.Error("Failed to create workspace",
			zap.String("user_uuid", userUUID.String()),
			zap.String("name", name),
			zap.Error(err))

		return nil, err
	}

	// Add workspace to user's workspace list
	err = s.userRepo.AddWorkspace(ctx, userUUID, workspace.UUID)
	if err != nil {
		s.logger.Error("Failed to add workspace to user",
			zap.String("user_uuid", userUUID.String()),
			zap.String("workspace_uuid", workspace.UUID.String()),
			zap.Error(err))

		return nil, err
	}

	s.logger.Info("Workspace created and assigned to user",
		zap.String("user_uuid", userUUID.String()),
		zap.String("workspace_uuid", workspace.UUID.String()),
		zap.String("name", name))

	return workspace, nil
}

func (s *WorkspaceService) ListUserWorkspaces(ctx context.Context, userUUID uuid.UUID) ([]*domain.Workspace, error) {
	s.logger.Debug("Listing workspaces for user", zap.String("user_uuid", userUUID.String()))

	// Get user to retrieve workspace UUIDs
	user, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil {
		s.logger.Error("Failed to find user",
			zap.String("user_uuid", userUUID.String()),
			zap.Error(err))

		return nil, err
	}

	if len(user.WorkspaceUUIDs) == 0 {
		s.logger.Info("User has no workspaces", zap.String("user_uuid", userUUID.String()))

		return []*domain.Workspace{}, nil
	}

	// Fetch all workspaces for the user
	workspaces := make([]*domain.Workspace, 0, len(user.WorkspaceUUIDs))
	for _, wsUUID := range user.WorkspaceUUIDs {
		workspace, err := s.workspaceRepo.FindByUUID(ctx, wsUUID)
		if err != nil {
			s.logger.Warn("Failed to find workspace, skipping",
				zap.String("workspace_uuid", wsUUID.String()),
				zap.Error(err))

			continue
		}

		workspaces = append(workspaces, workspace)
	}

	s.logger.Info("Workspaces listed successfully",
		zap.String("user_uuid", userUUID.String()),
		zap.Int("count", len(workspaces)))

	return workspaces, nil
}
