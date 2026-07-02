package repository

import (
	"context"
	"fmt"

	"github.com/infradohq/infracore/internal/domain"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
)

// AutoMigrate ensures that the required database tables and indexes exist.
func AutoMigrate(ctx context.Context, db *bun.DB, logger *zap.Logger) error {
	db.RegisterModel((*domain.UserWorkspace)(nil))
	db.RegisterModel((*domain.ScalingPolicy)(nil))

	tables := []any{
		(*domain.Workspace)(nil),
		(*domain.User)(nil),
		(*domain.UserWorkspace)(nil),
		(*domain.RefreshToken)(nil),
		(*domain.Region)(nil),
		(*domain.SeedCluster)(nil),
		(*domain.ClusterPlan)(nil),
		(*domain.ClusterVersion)(nil),
		(*domain.Cluster)(nil),
		(*domain.SeedClusterPortAllocation)(nil),
		(*domain.ScalingPolicy)(nil),
	}

	for _, table := range tables {
		query := db.NewCreateTable().
			Model(table).
			IfNotExists().
			WithForeignKeys()

		_, err := query.Exec(ctx)
		if err != nil {
			logger.Error("Failed to auto-migrate table",
				zap.String("table", fmt.Sprintf("%T", table)),
				zap.Error(err))

			return err
		}
	}

	// Explicit indexes that need custom names or are not implicitly created.
	indexes := []struct {
		name    string
		model   any
		columns []string
		unique  bool
	}{
		{"idx_regions_slug", (*domain.Region)(nil), []string{"slug"}, true},
		{"idx_users_email", (*domain.User)(nil), []string{"email"}, true},
		{"idx_regions_enabled", (*domain.Region)(nil), []string{"enabled"}, false},
		{"idx_seed_clusters_region_uuid", (*domain.SeedCluster)(nil), []string{"region_uuid"}, false},
		{"idx_seed_clusters_slug", (*domain.SeedCluster)(nil), []string{"slug"}, true},
		{"idx_seed_clusters_enabled", (*domain.SeedCluster)(nil), []string{"enabled"}, false},
		{"idx_cluster_versions_available", (*domain.ClusterVersion)(nil), []string{"available"}, false},
		{"idx_clusters_workspace_uuid", (*domain.Cluster)(nil), []string{"workspace_uuid"}, false},
		{"idx_clusters_seed_cluster_uuid", (*domain.Cluster)(nil), []string{"seed_cluster_uuid"}, false},
		{"idx_clusters_cluster_version_uuid", (*domain.Cluster)(nil), []string{"cluster_version_uuid"}, false},
		{"idx_refresh_tokens_token", (*domain.RefreshToken)(nil), []string{"token"}, true},
		{"idx_seed_cluster_ports_seed_port_unique", (*domain.SeedClusterPortAllocation)(nil), []string{"seed_cluster_uuid", "port"}, true},
		{"idx_seed_cluster_ports_cluster_type_unique", (*domain.SeedClusterPortAllocation)(nil), []string{"cluster_uuid", "port_type"}, true},
		{"idx_scaling_policies_workspace_uuid", (*domain.ScalingPolicy)(nil), []string{"workspace_uuid"}, false},
		{"idx_scaling_policies_name_workspace", (*domain.ScalingPolicy)(nil), []string{"name", "workspace_uuid"}, true},
	}

	for _, idx := range indexes {
		query := db.NewCreateIndex().
			Model(idx.model).
			Index(idx.name).
			IfNotExists()

		for _, col := range idx.columns {
			query.Column(col)
		}

		if idx.unique {
			query.Unique()
		}

		_, err := query.Exec(ctx)
		if err != nil {
			logger.Error("Failed to create index",
				zap.String("index", idx.name),
				zap.Error(err))

			return err
		}
	}

	return nil
}
