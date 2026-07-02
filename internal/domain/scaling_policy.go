package domain

import (
	"context"
	"time"

	"github.com/uptrace/bun"
)

type ScalingPolicy struct {
	bun.BaseModel `bun:"table:scaling_policies,alias:sp"`

	UUID            string    `bun:"uuid,pk,type:uuid,default:gen_random_uuid()" json:"uuid"`
	Name            string    `bun:"name,notnull" json:"name"`
	Description     string    `bun:"description" json:"description"`
	WorkspaceUUID   string    `bun:"workspace_uuid,notnull,type:uuid" json:"workspace_uuid"`
	MetricType      string    `bun:"metric_type,notnull" json:"metric_type"`
	Threshold       float64   `bun:"threshold,notnull" json:"threshold"`
	ScaleUpStep     int       `bun:"scale_up_step,notnull" json:"scale_up_step"`
	ScaleDownStep   int       `bun:"scale_down_step,notnull" json:"scale_down_step"`
	MinReplicas     int       `bun:"min_replicas,notnull" json:"min_replicas"`
	MaxReplicas     int       `bun:"max_replicas,notnull" json:"max_replicas"`
	CooldownSeconds int       `bun:"cooldown_seconds,notnull" json:"cooldown_seconds"`
	Enabled         bool      `bun:"enabled,notnull,default:true" json:"enabled"`
	CreatedAt       time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp" json:"created_at"`
	UpdatedAt       time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp" json:"updated_at"`
}

type ScalingPolicyEvaluationResult struct {
	Action      string `json:"action"`
	Recommended int    `json:"recommended"`
	Reason      string `json:"reason"`
}

type ScalingPolicyService interface {
	CreatePolicy(ctx context.Context, policy *ScalingPolicy) (*ScalingPolicy, error)
	GetPolicy(ctx context.Context, uuid string) (*ScalingPolicy, error)
	UpdatePolicy(ctx context.Context, policy *ScalingPolicy) (*ScalingPolicy, error)
	DeletePolicy(ctx context.Context, uuid string) error
	ListPoliciesByWorkspace(ctx context.Context, workspaceUUID string) ([]ScalingPolicy, error)
	EvaluatePolicy(ctx context.Context, uuid string, currentMetric float64) (*ScalingPolicyEvaluationResult, error)
}

type ScalingPolicyRepository interface {
	Create(ctx context.Context, policy *ScalingPolicy) error
	FindByUUID(ctx context.Context, uuid string) (*ScalingPolicy, error)
	Update(ctx context.Context, policy *ScalingPolicy) error
	Delete(ctx context.Context, uuid string) error
	ListByWorkspaceUUID(ctx context.Context, workspaceUUID string) ([]ScalingPolicy, error)
}
