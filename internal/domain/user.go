package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type User struct {
	bun.BaseModel `bun:"table:users"`

	UUID       uuid.UUID `bun:"uuid,pk,type:uuid,default:gen_random_uuid(),nullzero"`
	Email      string    `bun:"email,notnull,unique:idx_users_email"                 validate:"required,email,max=255"`
	Password   string    `bun:"password,notnull"                                     validate:"required,min=8"`
	FirstName  string    `bun:"first_name,notnull"                                   validate:"required,max=50"`
	LastName   string    `bun:"last_name,notnull"                                    validate:"required,max=50"`
	IsVerified bool      `bun:"is_verified,notnull,default:false"`
	CreatedAt  time.Time `bun:"created_at,notnull,default:now()"`
	UpdatedAt  time.Time `bun:"updated_at,notnull,default:now()"`
}

type RefreshToken struct {
	bun.BaseModel `bun:"table:refresh_tokens"`

	Token     string    `bun:"token,pk,type:varchar(36)"`
	UserUUID  uuid.UUID `bun:"user_uuid,type:uuid,notnull"`
	User      *User     `bun:"rel:belongs-to,join:user_uuid=uuid"`
	ExpiresAt time.Time `bun:"expires_at,notnull"`
	CreatedAt time.Time `bun:"created_at,notnull,default:now()"`
}

type UserWorkspace struct {
	bun.BaseModel `bun:"table:user_workspaces"`

	UserUUID      uuid.UUID  `bun:"user_uuid,pk,type:uuid"`
	User          *User      `bun:"rel:belongs-to,join:user_uuid=uuid"`
	WorkspaceUUID uuid.UUID  `bun:"workspace_uuid,pk,type:uuid"`
	Workspace     *Workspace `bun:"rel:belongs-to,join:workspace_uuid=uuid"`
}

type UserRepository interface {
	Create(ctx context.Context, user *User) error
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*User, error)
	AddWorkspace(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error
	RemoveWorkspace(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error
	EnsureWorkspaceMembership(ctx context.Context, userUUID, workspaceUUID uuid.UUID) error
	ListWorkspaceUUIDs(ctx context.Context, userUUID uuid.UUID) ([]uuid.UUID, error)
	CreateRefreshToken(ctx context.Context, token *RefreshToken) error
	FindRefreshToken(ctx context.Context, token string) (*RefreshToken, error)
}
