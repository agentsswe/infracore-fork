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

	tables := []any{
		(*domain.Workspace)(nil),
		(*domain.User)(nil),
		(*domain.UserWorkspace)(nil),
		(*domain.RefreshToken)(nil),
		(*domain.Region)(nil),
		(*domain.SeedCluster)(nil),
		(*domain.Plan)(nil),
		(*domain.ClusterVersion)(nil),
		(*domain.Cluster)(nil),
	}

	for _, table := range tables {
		if _, err := db.NewCreateTable().
			Model(table).
			IfNotExists().
			WithForeignKeys().
			Exec(ctx); err != nil {
			logger.Error("Failed to auto-migrate table",
				zap.String("table", fmt.Sprintf("%T", table)),
				zap.Error(err))
			return err
		}
	}

	// Explicit indexes that need custom names or are not implicitly created.
	indexes := []struct {
		name   string
		model  any
		column string
		unique bool
	}{
		{"idx_regions_slug", (*domain.Region)(nil), "slug", true},
		{"idx_users_email", (*domain.User)(nil), "email", true},
		{"idx_regions_name", (*domain.Region)(nil), "name", false},
		{"idx_regions_enabled", (*domain.Region)(nil), "enabled", false},
		{"idx_seed_clusters_region_uuid", (*domain.SeedCluster)(nil), "region_uuid", false},
		{"idx_seed_clusters_slug", (*domain.SeedCluster)(nil), "slug", true},
		{"idx_seed_clusters_enabled", (*domain.SeedCluster)(nil), "enabled", false},
		{"idx_cluster_versions_available", (*domain.ClusterVersion)(nil), "available", false},
		{"idx_clusters_workspace_uuid", (*domain.Cluster)(nil), "workspace_uuid", false},
		{"idx_clusters_seed_cluster_uuid", (*domain.Cluster)(nil), "seed_cluster_uuid", false},
		{"idx_clusters_cluster_version_uuid", (*domain.Cluster)(nil), "cluster_version_uuid", false},
		{"idx_refresh_tokens_token", (*domain.RefreshToken)(nil), "token", true},
	}

	for _, idx := range indexes {
		query := db.NewCreateIndex().
			Model(idx.model).
			Index(idx.name).
			Column(idx.column).
			IfNotExists()

		if idx.unique {
			query.Unique()
		}

		if _, err := query.Exec(ctx); err != nil {
			logger.Error("Failed to create index",
				zap.String("index", idx.name),
				zap.Error(err))
			return err
		}
	}

	return nil
}
