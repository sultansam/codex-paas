CREATE TABLE build_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    deployment_id UUID REFERENCES deployments(id) ON DELETE SET NULL,
    source_detection_id UUID REFERENCES source_detections(id) ON DELETE SET NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'success', 'failed', 'cancelled', 'expired')),
    priority INTEGER NOT NULL DEFAULT 0,
    queue_name VARCHAR(80) NOT NULL DEFAULT 'builds.default',
    worker_id VARCHAR(120),
    image_ref TEXT,
    image_digest TEXT,
    build_strategy VARCHAR(80),
    error_category VARCHAR(80),
    error_summary TEXT,
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 1,
    queued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    timeout_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX idx_build_jobs_status_priority ON build_jobs(status, priority DESC, queued_at ASC);
CREATE INDEX idx_build_jobs_project_created ON build_jobs(project_id, queued_at DESC);
CREATE INDEX idx_build_jobs_application_created ON build_jobs(application_id, queued_at DESC);
CREATE INDEX idx_build_jobs_deployment_id ON build_jobs(deployment_id);

CREATE TABLE runtime_nodes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(120) NOT NULL UNIQUE,
    region VARCHAR(80) NOT NULL DEFAULT 'local',
    provider VARCHAR(80) NOT NULL DEFAULT 'local',
    status VARCHAR(20) NOT NULL DEFAULT 'unknown'
        CHECK (status IN ('unknown', 'ready', 'draining', 'offline', 'maintenance')),
    agent_endpoint TEXT,
    agent_version VARCHAR(80),
    cpu_total_millicores INTEGER NOT NULL DEFAULT 0,
    cpu_allocated_millicores INTEGER NOT NULL DEFAULT 0,
    memory_total_mb INTEGER NOT NULL DEFAULT 0,
    memory_allocated_mb INTEGER NOT NULL DEFAULT 0,
    disk_total_mb INTEGER NOT NULL DEFAULT 0,
    disk_allocated_mb INTEGER NOT NULL DEFAULT 0,
    max_containers INTEGER NOT NULL DEFAULT 0,
    active_containers INTEGER NOT NULL DEFAULT 0,
    labels JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_heartbeat_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_runtime_nodes_status_region ON runtime_nodes(status, region);
CREATE INDEX idx_runtime_nodes_heartbeat ON runtime_nodes(last_heartbeat_at DESC);

CREATE TABLE application_releases (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    deployment_id UUID REFERENCES deployments(id) ON DELETE SET NULL,
    build_job_id UUID REFERENCES build_jobs(id) ON DELETE SET NULL,
    source_detection_id UUID REFERENCES source_detections(id) ON DELETE SET NULL,
    version VARCHAR(120) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'created'
        CHECK (status IN ('created', 'building', 'ready', 'active', 'retained', 'failed', 'rolled_back')),
    image_ref TEXT,
    image_digest TEXT,
    runtime VARCHAR(40),
    framework VARCHAR(80),
    build_strategy VARCHAR(80),
    config_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    build_plan JSONB NOT NULL DEFAULT '{}'::jsonb,
    activated_at TIMESTAMPTZ,
    retained_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (application_id, version)
);

CREATE INDEX idx_application_releases_application_created ON application_releases(application_id, created_at DESC);
CREATE INDEX idx_application_releases_status ON application_releases(status);
CREATE INDEX idx_application_releases_deployment_id ON application_releases(deployment_id);

CREATE TABLE container_instances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    release_id UUID REFERENCES application_releases(id) ON DELETE SET NULL,
    runtime_node_id UUID REFERENCES runtime_nodes(id) ON DELETE SET NULL,
    deployment_id UUID REFERENCES deployments(id) ON DELETE SET NULL,
    container_id VARCHAR(160),
    container_name VARCHAR(160) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'starting'
        CHECK (status IN ('starting', 'healthy', 'unhealthy', 'draining', 'stopped', 'failed')),
    host_ip VARCHAR(80),
    host_port INTEGER,
    internal_port INTEGER NOT NULL,
    health_check_path VARCHAR(255) NOT NULL DEFAULT '/',
    started_at TIMESTAMPTZ,
    last_health_check_at TIMESTAMPTZ,
    stopped_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX idx_container_instances_application_status ON container_instances(application_id, status);
CREATE INDEX idx_container_instances_release_id ON container_instances(release_id);
CREATE INDEX idx_container_instances_runtime_node_id ON container_instances(runtime_node_id);
CREATE UNIQUE INDEX idx_container_instances_active_name ON container_instances(container_name)
    WHERE status IN ('starting', 'healthy', 'unhealthy', 'draining');

CREATE TABLE routing_targets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    domain_id UUID REFERENCES domains(id) ON DELETE CASCADE,
    release_id UUID REFERENCES application_releases(id) ON DELETE SET NULL,
    container_instance_id UUID REFERENCES container_instances(id) ON DELETE SET NULL,
    route_key VARCHAR(255) NOT NULL,
    path_prefix VARCHAR(255) NOT NULL DEFAULT '/',
    target_url TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'switching', 'inactive', 'failed')),
    weight INTEGER NOT NULL DEFAULT 100 CHECK (weight >= 0 AND weight <= 100),
    is_primary BOOLEAN NOT NULL DEFAULT TRUE,
    switched_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_routing_targets_application_status ON routing_targets(application_id, status);
CREATE INDEX idx_routing_targets_domain_id ON routing_targets(domain_id);
CREATE INDEX idx_routing_targets_release_id ON routing_targets(release_id);
CREATE UNIQUE INDEX idx_routing_targets_primary_route ON routing_targets(project_id, route_key, path_prefix)
    WHERE is_primary = TRUE AND status IN ('active', 'switching');
