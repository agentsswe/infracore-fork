CREATE TABLE IF NOT EXISTS seeds (
    uuid UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug VARCHAR(255) NOT NULL UNIQUE,
    region_uuid UUID NOT NULL REFERENCES regions(uuid) ON DELETE CASCADE,
    endpoint VARCHAR(255) NOT NULL,
    cpu_capacity BIGINT NOT NULL CHECK (cpu_capacity >= 0),
    ram_capacity BIGINT NOT NULL CHECK (ram_capacity >= 0),
    storage_capacity BIGINT NOT NULL CHECK (storage_capacity >= 0),
    cpu_allocated BIGINT NOT NULL DEFAULT 0 CHECK (cpu_allocated >= 0 AND cpu_allocated <= cpu_capacity),
    ram_allocated BIGINT NOT NULL DEFAULT 0 CHECK (ram_allocated >= 0 AND ram_allocated <= ram_capacity),
    storage_allocated BIGINT NOT NULL DEFAULT 0 CHECK (storage_allocated >= 0 AND storage_allocated <= storage_capacity),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_seeds_region_uuid ON seeds(region_uuid);
CREATE INDEX idx_seeds_slug ON seeds(slug);
CREATE INDEX idx_seeds_created_at ON seeds(created_at DESC);
