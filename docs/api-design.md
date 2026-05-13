# API Design - AI-Native PaaS Indonesia

Dokumen ini mendefinisikan kontrak REST API untuk platform PaaS yang fokus pada individual developers dan freelancers di Indonesia. API dirancang untuk backend Go/Rust, frontend Next.js, PostgreSQL, Redis, dan deployment infrastructure di Tencent Cloud.

## 1. API Standards

### 1.1 Base URL dan Versioning

- Production: `https://api.<domain-platform>/v1`
- Staging: `https://api-staging.<domain-platform>/v1`
- Local: `http://localhost:8080/v1`

Semua endpoint menggunakan prefix `/v1`. Breaking changes berikutnya memakai `/v2`, sedangkan perubahan backward-compatible tetap di `/v1`.

### 1.2 Format Request

```http
Content-Type: application/json
Accept: application/json
Authorization: Bearer <access_token>
Idempotency-Key: <uuid> # optional untuk create/payment/deploy operation
```

### 1.3 Response Envelope

Single resource:

```json
{
  "data": {},
  "request_id": "req_01JABCDEF123"
}
```

Collection:

```json
{
  "data": [],
  "pagination": {
    "limit": 20,
    "has_more": true,
    "next_cursor": "eyJjcmVhdGVkX2F0Ijoi..."
  },
  "request_id": "req_01JABCDEF123"
}
```

Error:

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Request validation failed",
    "details": [
      {
        "field": "email",
        "reason": "Must be a valid email address"
      }
    ]
  },
  "request_id": "req_01JABCDEF123"
}
```

### 1.4 Common Status Codes

| Status | Meaning |
| --- | --- |
| `200` | Request berhasil |
| `201` | Resource dibuat |
| `202` | Job async diterima |
| `204` | Request berhasil tanpa body |
| `400` | Request invalid |
| `401` | Token/API key invalid atau expired |
| `403` | Tidak punya permission |
| `404` | Resource tidak ditemukan |
| `409` | Konflik state/resource |
| `422` | Validasi domain/business rule gagal |
| `429` | Rate limit exceeded |
| `500` | Internal server error |

### 1.5 Pagination, Filtering, Sorting

Query standar:

```http
GET /v1/projects?limit=20&cursor=<cursor>&sort=-created_at&search=api
```

Rules:

- `limit` default `20`, maksimum `100`.
- `sort=-created_at` berarti descending.
- Cursor harus opaque untuk client.

### 1.6 Authentication Model

Ada dua credential type:

- User session: JWT access token 15 menit + refresh token 7 hari.
- API key: untuk CLI dan integration, format `paas_live_<secret>` atau `paas_test_<secret>`.

Authorization memakai RBAC:

| Role | Scope |
| --- | --- |
| `owner` | Full control project, billing owner |
| `admin` | Full project control selain transfer ownership |
| `developer` | Deploy, edit app config, read logs/metrics |
| `viewer` | Read-only dashboard, logs, metrics |

## 2. Resource Models

### 2.1 User

```json
{
  "id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e111",
  "email": "dev@example.com",
  "full_name": "Nama Developer",
  "avatar_url": null,
  "timezone": "Asia/Jakarta",
  "email_verified": false,
  "created_at": "2026-04-30T03:00:00Z",
  "updated_at": "2026-04-30T03:00:00Z"
}
```

### 2.2 Project

```json
{
  "id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e222",
  "name": "warung-api",
  "description": "Backend API untuk aplikasi warung",
  "git_url": "https://github.com/user/warung-api.git",
  "default_branch": "main",
  "deployment_strategy": "rolling",
  "is_public": false,
  "owner": {
    "id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e111",
    "full_name": "Nama Developer"
  },
  "created_at": "2026-04-30T03:00:00Z",
  "updated_at": "2026-04-30T03:00:00Z"
}
```

### 2.3 Application

```json
{
  "id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e333",
  "project_id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e222",
  "name": "api",
  "runtime": "go",
  "status": "active",
  "build_command": "go build -o server ./cmd/api",
  "start_command": "./server",
  "health_check_path": "/healthz",
  "scaling_config": {
    "min_instances": 1,
    "max_instances": 3,
    "target_cpu_percent": 70
  },
  "ports": [
    {
      "internal": 8080,
      "external": 80,
      "protocol": "http"
    }
  ],
  "current_version": "sha-abc1234",
  "deployed_at": "2026-04-30T03:10:00Z"
}
```

### 2.4 Deployment

```json
{
  "id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e444",
  "project_id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e222",
  "application_id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e333",
  "deployment_number": 12,
  "status": "success",
  "branch": "main",
  "git_commit": {
    "sha": "abc1234",
    "message": "Add payment endpoint",
    "author": "Nama Developer",
    "timestamp": "2026-04-30T02:50:00Z"
  },
  "trigger_type": "manual",
  "triggered_by": {
    "id": "018f3f4d-2e4f-7c12-bb6d-2f5a4a70e111",
    "full_name": "Nama Developer"
  },
  "duration_ms": 82000,
  "created_at": "2026-04-30T03:00:00Z",
  "finished_at": "2026-04-30T03:01:22Z"
}
```

## 3. Authentication API

### `POST /auth/register`

Membuat user baru dan mengembalikan token pair.

Request:

```json
{
  "email": "dev@example.com",
  "password": "SecurePass123",
  "full_name": "Nama Developer",
  "timezone": "Asia/Jakarta"
}
```

Response `201`:

```json
{
  "data": {
    "user": {},
    "access_token": "jwt...",
    "refresh_token": "opaque_refresh_token",
    "token_type": "Bearer",
    "expires_in": 900
  },
  "request_id": "req_..."
}
```

Errors: `400`, `409`.

### `POST /auth/login`

Request:

```json
{
  "email": "dev@example.com",
  "password": "SecurePass123"
}
```

Response `200`: sama seperti register.

Errors: `401`, `429`.

### `POST /auth/refresh`

Request:

```json
{
  "refresh_token": "opaque_refresh_token"
}
```

Response `200`:

```json
{
  "data": {
    "access_token": "jwt...",
    "refresh_token": "new_opaque_refresh_token",
    "token_type": "Bearer",
    "expires_in": 900
  }
}
```

### `POST /auth/logout`

Request:

```json
{
  "refresh_token": "opaque_refresh_token"
}
```

Response `204`.

### `POST /auth/logout-all`

Invalidate semua refresh token milik user saat ini. Response `204`.

## 4. User API

### `GET /users/me`

Response `200`:

```json
{
  "data": {
    "id": "uuid",
    "email": "dev@example.com",
    "full_name": "Nama Developer",
    "avatar_url": null,
    "timezone": "Asia/Jakarta",
    "email_verified": true,
    "created_at": "2026-04-30T03:00:00Z",
    "updated_at": "2026-04-30T03:00:00Z"
  }
}
```

### `PATCH /users/me`

Request:

```json
{
  "full_name": "Nama Baru",
  "avatar_url": "https://cdn.example.com/avatar.png",
  "timezone": "Asia/Jakarta"
}
```

Response `200`: updated user.

### `POST /users/me/password`

Request:

```json
{
  "current_password": "SecurePass123",
  "new_password": "NewSecurePass123",
  "new_password_confirmation": "NewSecurePass123"
}
```

Response `200`:

```json
{
  "data": {
    "message": "Password updated successfully"
  }
}
```

### `GET /users/me/api-keys`

Response `200`:

```json
{
  "data": [
    {
      "id": "uuid",
      "name": "Local CLI",
      "key_prefix": "paas_live_abcd",
      "permissions": ["deployments:read", "deployments:write"],
      "last_used_at": null,
      "expires_at": null,
      "created_at": "2026-04-30T03:00:00Z"
    }
  ],
  "pagination": {}
}
```

### `POST /users/me/api-keys`

Request:

```json
{
  "name": "Local CLI",
  "permissions": ["projects:read", "deployments:write"],
  "expires_at": null
}
```

Response `201`:

```json
{
  "data": {
    "id": "uuid",
    "name": "Local CLI",
    "key": "paas_live_xxxxxxxxx",
    "key_prefix": "paas_live_abcd",
    "permissions": ["projects:read", "deployments:write"],
    "created_at": "2026-04-30T03:00:00Z"
  }
}
```

### `DELETE /users/me/api-keys/{key_id}`

Response `204`.

## 5. Project API

### `GET /projects`

Query:

| Parameter | Type | Description |
| --- | --- | --- |
| `limit` | integer | Default 20, max 100 |
| `cursor` | string | Cursor berikutnya |
| `search` | string | Search name/description |
| `owner` | boolean | `true` hanya project milik sendiri |
| `sort` | string | `created_at`, `-created_at`, `name`, `-updated_at` |

Response `200`: collection of project.

### `POST /projects`

Request:

```json
{
  "name": "warung-api",
  "description": "Backend API untuk aplikasi warung",
  "git_url": "https://github.com/user/warung-api.git",
  "default_branch": "main",
  "deployment_strategy": "rolling",
  "is_public": false
}
```

Response `201`: project.

### `GET /projects/{project_id}`

Response `200`:

```json
{
  "data": {
    "id": "uuid",
    "name": "warung-api",
    "description": "Backend API untuk aplikasi warung",
    "git_url": "https://github.com/user/warung-api.git",
    "default_branch": "main",
    "deployment_strategy": "rolling",
    "is_public": false,
    "owner": {},
    "collaborators": [],
    "stats": {
      "applications": 1,
      "deployments": 12,
      "domains": 1
    },
    "latest_deployment": {}
  }
}
```

### `PATCH /projects/{project_id}`

Request: partial project fields. Response `200`.

### `DELETE /projects/{project_id}`

Query:

- `force=true` required jika project masih punya active application/deployment.

Response `204`.

### `GET /projects/{project_id}/members`

Response `200`: list member.

### `POST /projects/{project_id}/members`

Request:

```json
{
  "email": "friend@example.com",
  "role": "developer"
}
```

Response `201`.

### `PATCH /projects/{project_id}/members/{user_id}`

Request:

```json
{
  "role": "viewer"
}
```

Response `200`.

### `DELETE /projects/{project_id}/members/{user_id}`

Response `204`.

## 6. Application API

### `GET /projects/{project_id}/applications`

Response `200`: list application.

### `POST /projects/{project_id}/applications`

Request:

```json
{
  "name": "api",
  "runtime": "go",
  "build_command": "go build -o server ./cmd/api",
  "start_command": "./server",
  "health_check_path": "/healthz",
  "health_check_interval": 30,
  "health_check_timeout": 10,
  "scaling_config": {
    "min_instances": 1,
    "max_instances": 3,
    "target_cpu_percent": 70
  },
  "environment": {
    "APP_ENV": {
      "value": "production",
      "secret": false
    },
    "DATABASE_URL": {
      "value": "postgres://...",
      "secret": true
    }
  },
  "ports": [
    {
      "internal": 8080,
      "external": 80,
      "protocol": "http"
    }
  ]
}
```

Response `201`: application.

### `GET /projects/{project_id}/applications/{application_id}`

Response includes current metrics, instances, active alerts, and recent events.

### `PATCH /projects/{project_id}/applications/{application_id}`

Partial update application config. Response `200`.

### `DELETE /projects/{project_id}/applications/{application_id}`

Response `204`.

### `POST /projects/{project_id}/applications/{application_id}/start`

Start stopped application. Response `202`.

### `POST /projects/{project_id}/applications/{application_id}/stop`

Stop running application. Response `202`.

### `POST /projects/{project_id}/applications/{application_id}/scale`

Request:

```json
{
  "min_instances": 1,
  "max_instances": 5,
  "desired_instances": 2
}
```

Response `202`.

## 7. Deployment API

### `POST /projects/{project_id}/source-detections`

Preview framework/runtime detection before deployment. V1 supports local `source_path` and public `git_url`.

Request:

```json
{
  "application_id": "uuid",
  "source_path": "examples/go-hello-app",
  "branch": "main"
}
```

Rules:

- Exactly one of `source_path` or `git_url` is required.
- Public Git URLs must use `http` or `https`.
- Private Git credentials are not supported in V1.

Response `201`: persisted source detection result.

Source detection intentionally does not read `.env*` files. Environment variables are configured manually or injected from platform-managed services.

### `GET /projects/{project_id}/deployments`

Query:

| Parameter | Type |
| --- | --- |
| `application_id` | uuid |
| `status` | string |
| `branch` | string |
| `created_after` | timestamp |
| `created_before` | timestamp |
| `limit` | integer |
| `cursor` | string |

Response `200`: deployment collection.

### `POST /projects/{project_id}/deployments`

Trigger deployment.

Request:

```json
{
  "application_id": "uuid",
  "branch": "main",
  "commit_sha": null,
  "environment_overrides": {},
  "build_overrides": {
    "build_command": null,
    "start_command": null
  }
}
```

Response `202`:

```json
{
  "data": {
    "deployment": {},
    "events_url": "/v1/projects/{project_id}/deployments/{deployment_id}/events"
  }
}
```

### `GET /projects/{project_id}/deployments/{deployment_id}`

Response includes deployment, steps, health checks, resource changes, and warnings.

### `GET /projects/{project_id}/deployments/{deployment_id}/logs`

Query:

- `stream=true` enables Server-Sent Events.
- `tail=200` returns last N lines.
- `level=info|warn|error`.

SSE event:

```text
event: log
data: {"timestamp":"2026-04-30T03:00:00Z","level":"info","source":"builder","message":"Building image"}
```

Worker failure logs include human-friendly metadata:

```json
{
  "level": "error",
  "source": "worker",
  "message": "Application image build failed.",
  "metadata": {
    "raw_error": "build command failed: exit status 1",
    "error_summary": {
      "category": "BUILD_FAILED",
      "summary": "Application image build failed.",
      "likely_causes": ["Dependency installation failed."],
      "suggested_fixes": ["Check build logs immediately before this error."]
    }
  }
}
```

Deployments also store the same `error_summary` in deployment metadata for dashboard summaries.

### `GET /projects/{project_id}/deployments/{deployment_id}/events`

SSE deployment lifecycle events.

```text
event: step.updated
data: {"step":"build","status":"running"}
```

### `POST /projects/{project_id}/deployments/{deployment_id}/cancel`

Cancel pending/running deployment. Response `202`.

### `POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Request:

```json
{
  "target_deployment_id": "uuid",
  "reason": "Previous version is more stable"
}
```

Response `202`: new rollback deployment.

## 8. Logs and Metrics API

### `GET /projects/{project_id}/applications/{application_id}/metrics`

Query:

| Parameter | Example |
| --- | --- |
| `metric` | `cpu_usage,memory_usage,request_count,p95_latency` |
| `start_time` | `2026-04-30T00:00:00Z` |
| `end_time` | `2026-04-30T03:00:00Z` |
| `interval` | `1m`, `5m`, `1h` |
| `instance_id` | optional |

Response:

```json
{
  "data": {
    "series": [
      {
        "metric": "cpu_usage",
        "unit": "percent",
        "points": [
          {
            "timestamp": "2026-04-30T03:00:00Z",
            "value": 42.5
          }
        ],
        "summary": {
          "min": 10.1,
          "max": 78.2,
          "avg": 39.4,
          "p95": 70.0
        }
      }
    ]
  }
}
```

### `GET /projects/{project_id}/applications/{application_id}/logs`

Query:

| Parameter | Description |
| --- | --- |
| `start_time` | Range start |
| `end_time` | Range end |
| `level` | `debug`, `info`, `warn`, `error` |
| `search` | Full text search |
| `instance_id` | Specific instance |
| `stream` | SSE if true |
| `limit` | default 100, max 1000 |
| `cursor` | pagination |

Response `200`: log entries.

## 9. Domain and SSL API

### `GET /projects/{project_id}/domains`

Response `200`: domain collection.

### `POST /projects/{project_id}/domains`

Request:

```json
{
  "domain": "api.example.id",
  "validation_method": "dns",
  "application_id": "uuid"
}
```

Response `201`:

```json
{
  "data": {
    "id": "uuid",
    "application_id": "uuid",
    "domain": "api.example.id",
    "validation_method": "dns",
    "validation_token": "paas-id-verify-api-example-id",
    "validation_status": "pending",
    "ssl_status": "pending"
  }
}
```

### `POST /projects/{project_id}/domains/{domain_id}/verify`

Manual verification retry. Response `200`.

### `DELETE /projects/{project_id}/domains/{domain_id}`

Response `204`.

## 10. Billing API

### `GET /billing/subscription`

Response `200`: current subscription and limits.

### `POST /billing/subscription/change`

Request:

```json
{
  "new_plan": "starter",
  "prorate": true
}
```

Response `200`.

### `GET /billing/usage`

Response includes usage for current billing period.

### `GET /billing/invoices`

Query: `status`, `limit`, `cursor`.

### `POST /billing/payments/initiate`

Request:

```json
{
  "invoice_id": "uuid",
  "payment_method": "gopay",
  "return_url": "https://app.<domain-platform>/billing"
}
```

Response `201`: payment URL or QR data.

### `POST /billing/payments/webhook`

Provider callback. Public endpoint, signature required.

Headers:

```http
X-Payment-Provider: midtrans
X-Signature: <signature>
```

Response `200`.

## 11. AI API

### `GET /ai/recommendations`

Query:

| Parameter | Description |
| --- | --- |
| `project_id` | optional |
| `application_id` | optional |
| `type` | `performance`, `cost`, `reliability`, `security` |
| `status` | `pending`, `implemented`, `dismissed` |

Response `200`: recommendation collection.

### `GET /ai/recommendations/deployments/{deployment_id}`

Returns deployment-specific recommendations.

### `POST /ai/recommendations/{recommendation_id}/dismiss`

Request:

```json
{
  "reason": "Not relevant for current architecture"
}
```

Response `204`.

### `POST /ai/recommendations/{recommendation_id}/implemented`

Mark recommendation as implemented. Response `204`.

### `GET /ai/insights/cost`

Query: `project_id`, `application_id`, `period=7d|30d|90d`.

Response:

```json
{
  "data": {
    "total_potential_savings_cents": 125000,
    "currency": "IDR",
    "insights": [
      {
        "type": "oversizing",
        "title": "Instance terlalu besar untuk traffic saat ini",
        "description": "CPU p95 hanya 18% selama 7 hari terakhir.",
        "current_cost_cents": 300000,
        "potential_savings_cents": 125000,
        "implementation_difficulty": "easy",
        "confidence_score": 0.82
      }
    ]
  }
}
```

### `GET /ai/anomalies`

Query: `severity`, `status`, `project_id`, `application_id`.

### `POST /ai/anomalies/{anomaly_id}/acknowledge`

Response `204`.

### `POST /ai/anomalies/{anomaly_id}/resolve`

Request:

```json
{
  "resolution_notes": "Memory leak fixed in version sha-abc1234"
}
```

Response `204`.

### `POST /ai/troubleshoot`

Request:

```json
{
  "application_id": "uuid",
  "problem_description": "API sering 502 setelah deploy terakhir",
  "attached_log_ids": ["uuid"],
  "time_range": {
    "start_time": "2026-04-30T02:00:00Z",
    "end_time": "2026-04-30T03:00:00Z"
  }
}
```

Response `200`:

```json
{
  "data": {
    "summary": "Kemungkinan besar startup command gagal karena environment variable DATABASE_URL kosong.",
    "confidence_score": 0.87,
    "evidence": [
      {
        "source": "logs",
        "message": "missing DATABASE_URL"
      }
    ],
    "recommended_actions": [
      {
        "title": "Tambahkan DATABASE_URL",
        "description": "Set environment variable di application settings lalu redeploy.",
        "risk": "low"
      }
    ]
  }
}
```

## 12. Webhook API

### `GET /projects/{project_id}/webhooks`

List outgoing webhooks.

### `POST /projects/{project_id}/webhooks`

Request:

```json
{
  "url": "https://example.com/webhook",
  "events": ["deployment.success", "deployment.failed", "alert.created"],
  "secret": "optional-secret"
}
```

Response `201`.

### `PATCH /projects/{project_id}/webhooks/{webhook_id}`

Update URL/events/status. Response `200`.

### `DELETE /projects/{project_id}/webhooks/{webhook_id}`

Response `204`.

## 13. CLI-Oriented API

CLI boleh memakai endpoint yang sama, plus endpoint convenience berikut.

### `GET /cli/bootstrap`

Returns current user, projects, default regions, supported runtimes, and CLI feature flags.

### `POST /cli/deploy`

Single-call deploy from CLI.

Request:

```json
{
  "project": "warung-api",
  "application": "api",
  "branch": "main",
  "commit_sha": "abc1234",
  "source_archive_url": "cos://bucket/archive.tar.gz"
}
```

Response `202`: deployment.

## 14. Initial MVP Endpoint Priority

1. Auth: register, login, refresh, logout.
2. Users: profile and API keys.
3. Projects: CRUD and members.
4. Applications: CRUD, env vars, scale, stop/start.
5. Deployments: trigger, status, logs, rollback.
6. Domains: add, verify, delete.
7. Metrics/logs dashboard.
8. AI recommendations, anomalies, troubleshoot.
9. Billing and local payments.
