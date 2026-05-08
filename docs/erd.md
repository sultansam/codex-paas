# ERD dan PostgreSQL Schema - AI-Native PaaS Indonesia

Dokumen ini berisi model data utama untuk platform PaaS. Schema dibuat untuk PostgreSQL, dengan UUID primary key untuk entity bisnis, `BIGSERIAL` untuk data high-volume seperti logs/metrics, JSONB untuk konfigurasi fleksibel, dan soft delete untuk resource user-facing.

## 1. Mermaid ERD

```mermaid
erDiagram
    users ||--o{ refresh_tokens : owns
    users ||--o{ api_keys : owns
    users ||--o{ projects : owns
    users ||--o{ project_members : joins
    users ||--o{ subscriptions : has
    users ||--o{ invoices : billed
    users ||--o{ payments : pays
    users ||--o{ ai_recommendations : receives

    projects ||--o{ project_members : has
    projects ||--o{ applications : contains
    projects ||--o{ deployments : records
    projects ||--o{ domains : maps
    projects ||--o{ alerts : scopes
    projects ||--o{ webhooks : emits
    projects ||--o{ ai_recommendations : scopes

    applications ||--o{ deployments : deployed_by
    applications ||--o{ application_instances : runs
    applications ||--o{ application_metrics : emits
    applications ||--o{ application_logs : writes
    applications ||--o{ domains : maps
    applications ||--o{ alerts : triggers
    applications ||--o{ ai_recommendations : scopes
    applications ||--o{ ai_anomaly_events : has

    deployments ||--o{ deployment_steps : contains
    deployments ||--o{ deployment_logs : writes
    deployments ||--o{ deployments : rollback_from

    subscriptions ||--o{ invoices : generates
    invoices ||--o{ payments : paid_by

    users {
        uuid id PK
        varchar email
        varchar password_hash
        varchar full_name
        varchar avatar_url
        varchar timezone
        boolean email_verified
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    projects {
        uuid id PK
        uuid owner_id FK
        varchar name
        text description
        varchar git_url
        varchar default_branch
        varchar deployment_strategy
        boolean is_public
        jsonb metadata
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    applications {
        uuid id PK
        uuid project_id FK
        varchar name
        varchar runtime
        text build_command
        text start_command
        varchar health_check_path
        integer health_check_interval
        integer health_check_timeout
        jsonb scaling_config
        jsonb environment
        jsonb ports
        varchar status
        varchar current_version
        timestamptz deployed_at
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    deployments {
        uuid id PK
        uuid project_id FK
        uuid application_id FK
        integer deployment_number
        varchar status
        varchar git_commit_sha
        varchar branch
        varchar trigger_type
        uuid triggered_by FK
        uuid rollback_from_id FK
        integer duration_ms
        timestamptz created_at
        timestamptz finished_at
    }
```

## 2. Schema Notes

- `citext` digunakan untuk email supaya case-insensitive tanpa generated lowercase column.
- `pgcrypto` digunakan untuk `gen_random_uuid()`.
- `deleted_at IS NULL` dipakai untuk soft-delete resource utama.
- Secrets dalam `applications.environment` harus dienkripsi di application layer sebelum masuk DB.
- `application_metrics`, `application_logs`, dan `deployment_logs` idealnya dipartisi berdasarkan waktu saat volume sudah besar.
- Untuk MVP, bisa mulai tanpa partitioning dulu, lalu migrasikan saat retention/log volume sudah jelas.

## 3. PostgreSQL DDL

```sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email CITEXT NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    full_name VARCHAR(100) NOT NULL,
    avatar_url VARCHAR(500),
    timezone VARCHAR(50) NOT NULL DEFAULT 'Asia/Jakarta',
    email_verified BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX idx_users_created_at ON users(created_at);
CREATE INDEX idx_users_active ON users(id) WHERE deleted_at IS NULL;

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash VARCHAR(255) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ
);

CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_tokens_active ON refresh_tokens(token_hash, expires_at)
    WHERE revoked_at IS NULL;

CREATE TABLE api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(50) NOT NULL,
    key_hash VARCHAR(255) NOT NULL UNIQUE,
    key_prefix VARCHAR(32) NOT NULL,
    permissions JSONB NOT NULL DEFAULT '[]'::jsonb,
    last_used_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

CREATE INDEX idx_api_keys_user_id ON api_keys(user_id);
CREATE INDEX idx_api_keys_active ON api_keys(key_hash)
    WHERE revoked_at IS NULL;

CREATE TABLE projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,
    description TEXT,
    git_url VARCHAR(500),
    default_branch VARCHAR(100) NOT NULL DEFAULT 'main',
    deployment_strategy VARCHAR(20) NOT NULL DEFAULT 'rolling'
        CHECK (deployment_strategy IN ('rolling', 'blue_green', 'canary')),
    is_public BOOLEAN NOT NULL DEFAULT FALSE,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX idx_projects_owner_name_active ON projects(owner_id, name)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_projects_owner_id ON projects(owner_id);
CREATE INDEX idx_projects_created_at ON projects(created_at DESC);

CREATE TABLE project_members (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(20) NOT NULL DEFAULT 'developer'
        CHECK (role IN ('admin', 'developer', 'viewer')),
    invited_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, user_id)
);

CREATE INDEX idx_project_members_project_id ON project_members(project_id);
CREATE INDEX idx_project_members_user_id ON project_members(user_id);

CREATE TABLE applications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name VARCHAR(50) NOT NULL,
    runtime VARCHAR(20) NOT NULL
        CHECK (runtime IN ('node', 'python', 'go', 'rust', 'static', 'docker', 'java', 'ruby', 'php')),
    build_command TEXT,
    start_command TEXT,
    health_check_path VARCHAR(255) NOT NULL DEFAULT '/',
    health_check_interval INTEGER NOT NULL DEFAULT 30,
    health_check_timeout INTEGER NOT NULL DEFAULT 10,
    scaling_config JSONB NOT NULL DEFAULT '{"min_instances": 1, "max_instances": 3, "target_cpu_percent": 70}'::jsonb,
    environment JSONB NOT NULL DEFAULT '{}'::jsonb,
    ports JSONB NOT NULL DEFAULT '[{"internal": 3000, "external": 80, "protocol": "http"}]'::jsonb,
    status VARCHAR(20) NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'deploying', 'stopped', 'error', 'suspending')),
    current_version VARCHAR(80),
    deployed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX idx_applications_project_name_active ON applications(project_id, name)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_applications_project_id ON applications(project_id);
CREATE INDEX idx_applications_status ON applications(status) WHERE deleted_at IS NULL;

CREATE TABLE deployments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE RESTRICT,
    deployment_number INTEGER NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'building', 'deploying', 'success', 'failed', 'rolled_back', 'cancelled')),
    git_commit_sha VARCHAR(64),
    git_commit_message TEXT,
    git_commit_author VARCHAR(255),
    git_commit_timestamp TIMESTAMPTZ,
    branch VARCHAR(100),
    trigger_type VARCHAR(20) NOT NULL DEFAULT 'manual'
        CHECK (trigger_type IN ('manual', 'webhook', 'schedule', 'rollback', 'cli')),
    triggered_by UUID REFERENCES users(id) ON DELETE SET NULL,
    rollback_from_id UUID REFERENCES deployments(id) ON DELETE SET NULL,
    duration_ms INTEGER,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    UNIQUE (project_id, deployment_number)
);

CREATE INDEX idx_deployments_project_created ON deployments(project_id, created_at DESC);
CREATE INDEX idx_deployments_application_created ON deployments(application_id, created_at DESC);
CREATE INDEX idx_deployments_status ON deployments(status);
CREATE INDEX idx_deployments_branch ON deployments(branch) WHERE branch IS NOT NULL;

CREATE TABLE deployment_steps (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deployment_id UUID NOT NULL REFERENCES deployments(id) ON DELETE CASCADE,
    step_order INTEGER NOT NULL,
    step_type VARCHAR(30) NOT NULL
        CHECK (step_type IN ('clone', 'build', 'test', 'optimize', 'deploy', 'migrate', 'verify')),
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'running', 'success', 'failed', 'skipped', 'cancelled')),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    logs JSONB NOT NULL DEFAULT '[]'::jsonb,
    error_message TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (deployment_id, step_order)
);

CREATE INDEX idx_deployment_steps_deployment_id ON deployment_steps(deployment_id);

CREATE TABLE deployment_logs (
    id BIGSERIAL PRIMARY KEY,
    deployment_id UUID NOT NULL REFERENCES deployments(id) ON DELETE CASCADE,
    step_id UUID REFERENCES deployment_steps(id) ON DELETE SET NULL,
    level VARCHAR(10) NOT NULL CHECK (level IN ('debug', 'info', 'warn', 'error')),
    source VARCHAR(50) NOT NULL,
    message TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_deployment_logs_deployment_time ON deployment_logs(deployment_id, timestamp DESC);
CREATE INDEX idx_deployment_logs_level ON deployment_logs(level) WHERE level IN ('warn', 'error');

CREATE TABLE application_instances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    instance_id VARCHAR(100) NOT NULL,
    region VARCHAR(50) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'starting'
        CHECK (status IN ('starting', 'running', 'stopping', 'stopped', 'error')),
    cpu_limit VARCHAR(20),
    memory_limit VARCHAR(20),
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    stopped_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (application_id, instance_id)
);

CREATE INDEX idx_application_instances_application_id ON application_instances(application_id);
CREATE INDEX idx_application_instances_active ON application_instances(application_id, status)
    WHERE status IN ('starting', 'running');
CREATE INDEX idx_application_instances_region ON application_instances(region);

CREATE TABLE application_metrics (
    id BIGSERIAL PRIMARY KEY,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    instance_id VARCHAR(100),
    metric_name VARCHAR(80) NOT NULL,
    metric_value DECIMAL(20, 6) NOT NULL,
    metric_unit VARCHAR(30),
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_application_metrics_app_time ON application_metrics(application_id, recorded_at DESC);
CREATE INDEX idx_application_metrics_name_time ON application_metrics(metric_name, recorded_at DESC);

CREATE TABLE application_logs (
    id BIGSERIAL PRIMARY KEY,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    instance_id VARCHAR(100),
    level VARCHAR(10) NOT NULL CHECK (level IN ('debug', 'info', 'warn', 'error')),
    message TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_application_logs_app_time ON application_logs(application_id, timestamp DESC);
CREATE INDEX idx_application_logs_level_time ON application_logs(level, timestamp DESC)
    WHERE level IN ('warn', 'error');
CREATE INDEX idx_application_logs_instance ON application_logs(instance_id)
    WHERE instance_id IS NOT NULL;

CREATE TABLE domains (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    application_id UUID REFERENCES applications(id) ON DELETE CASCADE,
    domain VARCHAR(255) NOT NULL UNIQUE,
    validation_method VARCHAR(10) NOT NULL DEFAULT 'dns'
        CHECK (validation_method IN ('dns', 'file')),
    validation_token VARCHAR(255),
    validation_status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (validation_status IN ('pending', 'verified', 'failed')),
    ssl_certificate_id VARCHAR(255),
    ssl_status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (ssl_status IN ('pending', 'provisioning', 'active', 'expired', 'failed')),
    ssl_expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_domains_project_id ON domains(project_id);
CREATE INDEX idx_domains_application_id ON domains(application_id);
CREATE INDEX idx_domains_validation_status ON domains(validation_status);

CREATE TABLE alerts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID REFERENCES projects(id) ON DELETE CASCADE,
    application_id UUID REFERENCES applications(id) ON DELETE CASCADE,
    severity VARCHAR(10) NOT NULL CHECK (severity IN ('warning', 'critical')),
    alert_type VARCHAR(80) NOT NULL,
    title VARCHAR(200) NOT NULL,
    description TEXT,
    detected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    acknowledged_at TIMESTAMPTZ,
    acknowledged_by UUID REFERENCES users(id) ON DELETE SET NULL,
    resolved_at TIMESTAMPTZ,
    resolved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    CHECK (project_id IS NOT NULL OR application_id IS NOT NULL)
);

CREATE INDEX idx_alerts_project_active ON alerts(project_id, detected_at DESC) WHERE resolved_at IS NULL;
CREATE INDEX idx_alerts_application_active ON alerts(application_id, detected_at DESC) WHERE resolved_at IS NULL;
CREATE INDEX idx_alerts_severity_active ON alerts(severity) WHERE resolved_at IS NULL;

CREATE TABLE subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan_type VARCHAR(20) NOT NULL DEFAULT 'free'
        CHECK (plan_type IN ('free', 'starter', 'professional', 'business', 'enterprise')),
    status VARCHAR(20) NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'trial', 'cancelled', 'expired', 'past_due')),
    current_period_start TIMESTAMPTZ NOT NULL,
    current_period_end TIMESTAMPTZ NOT NULL,
    trial_end TIMESTAMPTZ,
    cancel_at_period_end BOOLEAN NOT NULL DEFAULT FALSE,
    cancelled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_subscriptions_one_active_per_user ON subscriptions(user_id)
    WHERE status IN ('active', 'trial', 'past_due');
CREATE INDEX idx_subscriptions_period_end ON subscriptions(current_period_end)
    WHERE status IN ('active', 'trial', 'past_due');

CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    subscription_id UUID REFERENCES subscriptions(id) ON DELETE SET NULL,
    invoice_number VARCHAR(50) NOT NULL UNIQUE,
    amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
    currency VARCHAR(3) NOT NULL DEFAULT 'IDR',
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('draft', 'pending', 'paid', 'failed', 'refunded', 'cancelled')),
    period_start TIMESTAMPTZ NOT NULL,
    period_end TIMESTAMPTZ NOT NULL,
    paid_at TIMESTAMPTZ,
    payment_method VARCHAR(30),
    payment_reference VARCHAR(255),
    pdf_url VARCHAR(500),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_invoices_user_created ON invoices(user_id, created_at DESC);
CREATE INDEX idx_invoices_status ON invoices(status);

CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invoice_id UUID REFERENCES invoices(id) ON DELETE SET NULL,
    amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
    currency VARCHAR(3) NOT NULL DEFAULT 'IDR',
    payment_method VARCHAR(30) NOT NULL
        CHECK (payment_method IN ('gopay', 'ovo', 'dana', 'bank_transfer', 'credit_card', 'qris')),
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'success', 'failed', 'expired', 'cancelled')),
    external_transaction_id VARCHAR(255),
    payment_url TEXT,
    qr_code_data TEXT,
    expires_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    failure_reason TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_payments_user_created ON payments(user_id, created_at DESC);
CREATE INDEX idx_payments_invoice_id ON payments(invoice_id);
CREATE INDEX idx_payments_external_id ON payments(external_transaction_id)
    WHERE external_transaction_id IS NOT NULL;
CREATE INDEX idx_payments_pending_expiry ON payments(expires_at)
    WHERE status = 'pending';

CREATE TABLE ai_recommendations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id UUID REFERENCES projects(id) ON DELETE CASCADE,
    application_id UUID REFERENCES applications(id) ON DELETE CASCADE,
    recommendation_type VARCHAR(50) NOT NULL
        CHECK (recommendation_type IN ('performance', 'cost', 'reliability', 'security')),
    title VARCHAR(200) NOT NULL,
    description TEXT NOT NULL,
    impact_score DECIMAL(3, 2) CHECK (impact_score >= 0 AND impact_score <= 1),
    confidence_score DECIMAL(3, 2) CHECK (confidence_score >= 0 AND confidence_score <= 1),
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'implemented', 'dismissed')),
    implemented_at TIMESTAMPTZ,
    dismissed_at TIMESTAMPTZ,
    dismissed_reason TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ai_recommendations_user_status ON ai_recommendations(user_id, status);
CREATE INDEX idx_ai_recommendations_project ON ai_recommendations(project_id);
CREATE INDEX idx_ai_recommendations_application ON ai_recommendations(application_id);
CREATE INDEX idx_ai_recommendations_impact_pending ON ai_recommendations(impact_score DESC)
    WHERE status = 'pending';

CREATE TABLE ai_anomaly_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    severity VARCHAR(10) NOT NULL CHECK (severity IN ('warning', 'critical')),
    metric_name VARCHAR(80) NOT NULL,
    description TEXT,
    anomaly_score DECIMAL(3, 2) CHECK (anomaly_score >= 0 AND anomaly_score <= 1),
    baseline_value DECIMAL(20, 6),
    actual_value DECIMAL(20, 6),
    suggested_actions JSONB NOT NULL DEFAULT '[]'::jsonb,
    status VARCHAR(20) NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'investigating', 'resolved', 'false_positive')),
    detected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    acknowledged_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ,
    resolution_notes TEXT
);

CREATE INDEX idx_ai_anomaly_application_detected ON ai_anomaly_events(application_id, detected_at DESC);
CREATE INDEX idx_ai_anomaly_active_severity ON ai_anomaly_events(severity)
    WHERE status = 'active';

CREATE TABLE webhooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    events JSONB NOT NULL DEFAULT '[]'::jsonb,
    secret_hash VARCHAR(255),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    last_delivery_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_webhooks_project_id ON webhooks(project_id);
CREATE INDEX idx_webhooks_enabled ON webhooks(project_id, enabled);
```

## 4. Triggers and Helper Functions

```sql
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_projects_updated_at
    BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_project_members_updated_at
    BEFORE UPDATE ON project_members
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_applications_updated_at
    BEFORE UPDATE ON applications
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_domains_updated_at
    BEFORE UPDATE ON domains
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_subscriptions_updated_at
    BEFORE UPDATE ON subscriptions
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_invoices_updated_at
    BEFORE UPDATE ON invoices
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_payments_updated_at
    BEFORE UPDATE ON payments
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
```

Deployment number harus aman dari race condition. Gunakan counter row dengan lock, bukan `MAX(deployment_number) + 1` di production.

```sql
CREATE TABLE project_counters (
    project_id UUID PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    next_deployment_number INTEGER NOT NULL DEFAULT 1
);

CREATE OR REPLACE FUNCTION next_deployment_number(p_project_id UUID)
RETURNS INTEGER AS $$
DECLARE
    result INTEGER;
BEGIN
    INSERT INTO project_counters(project_id, next_deployment_number)
    VALUES (p_project_id, 2)
    ON CONFLICT (project_id)
    DO UPDATE SET next_deployment_number = project_counters.next_deployment_number + 1
    RETURNING next_deployment_number - 1 INTO result;

    RETURN result;
END;
$$ LANGUAGE plpgsql;
```

## 5. Optional Partitioning for Logs and Metrics

Untuk volume kecil, table biasa cukup. Saat platform mulai menerima banyak logs/metrics, migrasikan ke partitioned tables:

```sql
-- Contoh pola untuk versi production-scale.
CREATE TABLE application_logs_partitioned (
    LIKE application_logs INCLUDING ALL
) PARTITION BY RANGE (timestamp);

CREATE TABLE application_logs_2026_04
    PARTITION OF application_logs_partitioned
    FOR VALUES FROM ('2026-04-01') TO ('2026-05-01');
```

Retention awal yang disarankan:

| Data | Free | Paid |
| --- | --- | --- |
| Application logs | 3 hari | 14-30 hari |
| Deployment logs | 14 hari | 90 hari |
| Raw metrics | 7 hari | 30 hari |
| Aggregated metrics | 30 hari | 1 tahun |
| Deployment history | unlimited metadata | unlimited metadata |

## 6. MVP Migration Order

1. Extensions, users, refresh tokens, API keys.
2. Projects and project members.
3. Applications.
4. Deployments, deployment steps, deployment logs.
5. Instances, application logs, application metrics.
6. Domains and alerts.
7. Subscriptions, invoices, payments.
8. AI recommendations, anomaly events.
9. Webhooks.

## 7. Data Integrity Rules

- Project owner tidak masuk `project_members` sebagai `owner`; ownership disimpan di `projects.owner_id`.
- Collaborator role hanya `admin`, `developer`, atau `viewer`.
- Deployment selalu terkait ke satu `application_id`, bukan hanya project.
- `domains.project_id` wajib ada untuk ownership, `application_id` optional untuk binding ke app tertentu.
- Invoice tidak dihapus meski user soft-deleted, karena harus tetap tersedia untuk audit.
- Refresh token dan API key tidak disimpan plaintext, hanya hash.
- Environment secret tidak disimpan plaintext di JSONB.

