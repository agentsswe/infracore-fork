-- Test data for regions and seed clusters
-- Insert test region: us-east-1
INSERT INTO regions (
    slug,
    name,
    location,
    region_area,
    enabled,
    created_at,
    updated_at
) VALUES (
    'us-east-1',
    'US East (N. Virginia)',
    'Northern Virginia',
    'Americas',
    true,
    NOW(),
    NOW()
) ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    location = EXCLUDED.location,
    region_area = EXCLUDED.region_area,
    enabled = EXCLUDED.enabled,
    updated_at = NOW();

-- Insert test seed cluster: seed1
-- Note: This assumes the region 'us-east-1' exists
INSERT INTO seed_clusters (
    slug,
    region_uuid,
    enabled,
    cpu_capacity,
    ram_capacity,
    api_port_start,
    api_port_end,
    konnectivity_port_start,
    konnectivity_port_end,
    cpu_allocated,
    ram_allocated,
    created_at,
    updated_at
) VALUES (
    'seed1',
    (SELECT uuid FROM regions WHERE slug = 'us-east-1'),
    true,
    64000,  -- 64 cores in millicores
    131072, -- 128 GB RAM in MB
    30000,
    30999,
    31000,
    31999,
    0,
    0,
    NOW(),
    NOW()
) ON CONFLICT (slug) DO UPDATE SET
    region_uuid = EXCLUDED.region_uuid,
    enabled = EXCLUDED.enabled,
    cpu_capacity = EXCLUDED.cpu_capacity,
    ram_capacity = EXCLUDED.ram_capacity,
    api_port_start = EXCLUDED.api_port_start,
    api_port_end = EXCLUDED.api_port_end,
    konnectivity_port_start = EXCLUDED.konnectivity_port_start,
    konnectivity_port_end = EXCLUDED.konnectivity_port_end,
    updated_at = NOW();

-- Insert test cluster versions
INSERT INTO cluster_versions (
    name,
    available,
    created_at,
    updated_at
) VALUES 
    ('v1.34.1', true, NOW(), NOW())
ON CONFLICT (name) DO UPDATE SET
    available = EXCLUDED.available,
    updated_at = NOW();

-- Insert test cluster plans
-- Note: Run this only once or clear plans table first to avoid duplicates
INSERT INTO plans (
    name,
    description,
    cpu,
    ram,
    storage,
    replicas,
    price,
    created_at,
    updated_at
) 
SELECT 'small', 'Small cluster for development and testing', 2000, 4096, 20480, 1, 50.00, NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM plans WHERE name = 'small')
UNION ALL
SELECT 'medium', 'Medium cluster for staging and small production workloads', 4000, 8192, 51200, 3, 150.00, NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM plans WHERE name = 'medium')
UNION ALL
SELECT 'large', 'Large cluster for production workloads', 8000, 16384, 102400, 3, 300.00, NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM plans WHERE name = 'large');

-- Verify the data
SELECT 'Regions:' as info;
SELECT uuid, slug, name, location, region_area, enabled FROM regions WHERE slug = 'us-east-1';

SELECT 'Seed Clusters:' as info;
SELECT 
    sc.uuid, 
    sc.slug, 
    r.slug as region_slug,
    sc.enabled,
    sc.cpu_capacity,
    sc.ram_capacity,
    sc.api_port_start,
    sc.api_port_end,
    sc.konnectivity_port_start,
    sc.konnectivity_port_end
FROM seed_clusters sc
JOIN regions r ON sc.region_uuid = r.uuid
WHERE sc.slug = 'seed1';

SELECT 'Cluster Versions:' as info;
SELECT uuid, name, available FROM cluster_versions ORDER BY name;

SELECT 'Cluster Plans:' as info;
SELECT uuid, name, cpu, ram, storage, replicas, price FROM plans ORDER BY cpu;
