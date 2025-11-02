package repository

import (
	"context"
	"database/sql"
	"errors"
	"io"

	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
)

type seedClusterPortRepo struct {
	db     *bun.DB
	logger *zap.Logger
}

func NewSeedClusterPortRepository(db *bun.DB, logger *zap.Logger) domain.SeedClusterPortRepository {
	return &seedClusterPortRepo{db: db, logger: logger}
}

func (r *seedClusterPortRepo) AllocatePort(
	ctx context.Context,
	seedUUID, clusterUUID uuid.UUID,
	portType domain.SeedClusterPortType,
	portStart, portEnd int,
) (int, error) {
	if portStart <= 0 || portEnd <= 0 || portStart > portEnd {
		return 0, domain.ErrInvalidPortRange
	}

	var allocatedPort int

	err := r.db.RunInTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted}, func(ctx context.Context, tx bun.Tx) error {
		existing := new(domain.SeedClusterPortAllocation)

		err := tx.NewSelect().
			Model(existing).
			Where("seed_cluster_uuid = ?", seedUUID).
			Where("cluster_uuid = ?", clusterUUID).
			Where("port_type = ?", portType).
			Limit(1).
			Scan(ctx)
		if err == nil {
			allocatedPort = existing.Port

			return nil
		} else if !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, io.EOF) {
			r.logger.Error("Failed to check existing seed port allocation",
				zap.String("seed_uuid", seedUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()),
				zap.String("port_type", string(portType)),
				zap.Error(err))

			return err
		}

		rawSQL := `
WITH candidate AS (
    SELECT gs.port
    FROM generate_series(?::int, ?::int) AS gs(port)
    WHERE NOT EXISTS (
        SELECT 1
        FROM seed_cluster_port_allocations scp
        WHERE scp.seed_cluster_uuid = ?
          AND scp.port_type = ?
          AND scp.port = gs.port
        FOR UPDATE SKIP LOCKED
    )
    ORDER BY gs.port
    LIMIT 1
)
INSERT INTO seed_cluster_port_allocations (seed_cluster_uuid, cluster_uuid, port, port_type, allocated_at)
SELECT ?, ?, port, ?, now()
FROM candidate
ON CONFLICT (cluster_uuid, port_type) DO NOTHING
RETURNING port;
`

		err = tx.NewRaw(
			rawSQL,
			portStart,
			portEnd,
			seedUUID,
			portType,
			seedUUID,
			clusterUUID,
			portType,
		).Scan(ctx, &allocatedPort)
		if err == nil {
			r.logger.Debug("Allocated seed cluster port",
				zap.String("seed_uuid", seedUUID.String()),
				zap.String("cluster_uuid", clusterUUID.String()),
				zap.Int("port", allocatedPort),
				zap.String("port_type", string(portType)))

			return nil
		}

		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, io.EOF) {
			return domain.ErrNoAvailablePorts
		}

		return err
	})
	if err != nil {
		return 0, err
	}

	if allocatedPort == 0 {
		return 0, domain.ErrNoAvailablePorts
	}

	return allocatedPort, nil
}

func (r *seedClusterPortRepo) ReleasePort(ctx context.Context, seedUUID, clusterUUID uuid.UUID, portType domain.SeedClusterPortType) error {
	res, err := r.db.NewDelete().
		Model((*domain.SeedClusterPortAllocation)(nil)).
		Where("seed_cluster_uuid = ?", seedUUID).
		Where("cluster_uuid = ?", clusterUUID).
		Where("port_type = ?", portType).
		Exec(ctx)
	if err != nil {
		r.logger.Error("Failed to release seed port allocation",
			zap.String("seed_uuid", seedUUID.String()),
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("port_type", string(portType)),
			zap.Error(err))

		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		r.logger.Debug("No seed port allocation found to release",
			zap.String("seed_uuid", seedUUID.String()),
			zap.String("cluster_uuid", clusterUUID.String()),
			zap.String("port_type", string(portType)))
	}

	return nil
}
