CREATE TABLE IF NOT EXISTS regions (
    uuid UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);

CREATE INDEX idx_regions_name ON regions(name);
CREATE INDEX idx_regions_enabled ON regions(enabled);
