CREATE TABLE source_detections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    application_id UUID REFERENCES applications(id) ON DELETE SET NULL,
    deployment_id UUID REFERENCES deployments(id) ON DELETE SET NULL,
    source_type VARCHAR(20) NOT NULL CHECK (source_type IN ('local_path', 'git')),
    source_ref TEXT NOT NULL,
    branch VARCHAR(100),
    runtime VARCHAR(40) NOT NULL,
    framework VARCHAR(80) NOT NULL,
    package_manager VARCHAR(40),
    build_strategy VARCHAR(80) NOT NULL,
    install_command TEXT,
    build_command TEXT,
    start_command TEXT,
    output_directory TEXT,
    internal_port INTEGER NOT NULL,
    health_check_path VARCHAR(255) NOT NULL DEFAULT '/',
    confidence INTEGER NOT NULL CHECK (confidence >= 0 AND confidence <= 100),
    reasons JSONB NOT NULL DEFAULT '[]'::jsonb,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_source_detections_project_created ON source_detections(project_id, created_at DESC);
CREATE INDEX idx_source_detections_application_created ON source_detections(application_id, created_at DESC);
CREATE INDEX idx_source_detections_deployment_id ON source_detections(deployment_id);
