CREATE TABLE IF NOT EXISTS clusters (
    uuid UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    seed_cluster_uuid UUID NOT NULL REFERENCES seed_clusters(uuid) ON DELETE RESTRICT,
    workspace_uuid UUID NOT NULL REFERENCES workspaces(uuid) ON DELETE CASCADE,
    version VARCHAR(50) NOT NULL,
    node_cidr CIDR NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP
);

CREATE INDEX idx_clusters_workspace_uuid ON clusters(workspace_uuid);
CREATE INDEX idx_clusters_seed_cluster_uuid ON clusters(seed_cluster_uuid);
