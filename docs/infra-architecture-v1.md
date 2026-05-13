# Infrastructure Architecture v1

Dokumen ini adalah pegangan arsitektur untuk membawa PaaS Indonesia dari demo lokal menjadi platform multi-tenant yang bisa menangani banyak user, banyak project, dan banyak build paralel.

## Goals

- Build dan deploy container user secara aman, terukur, dan bisa diobservasi.
- Pisahkan control plane, build plane, runtime plane, dan edge plane.
- Hindari Docker-in-Docker sebagai fondasi utama runtime.
- Siapkan worker pool dan runtime node pool sejak awal desain.
- Gunakan blue-green deployment sebagai strategi default.
- Tetap bisa berjalan sederhana di satu VPS, tetapi desainnya tidak mentok saat perlu scale out.

## Non-Goals Awal

- Kubernetes penuh pada fase pertama.
- Multi-region active-active sejak hari pertama.
- Strong sandbox seperti Firecracker/gVisor sejak MVP awal.
- Billing metering real-time presisi tinggi sejak MVP awal.

## High-Level Architecture

```txt
Internet
  -> Edge Proxy (Traefik/Caddy/Envoy)
  -> Runtime Nodes
  -> App Containers

Dashboard
  -> API
  -> Postgres
  -> Queue
  -> Builder Workers
  -> BuildKit
  -> Registry
  -> Runtime Scheduler
  -> Runtime Agents
  -> Docker Engine / containerd
```

## Planes

### Control Plane

Control plane menyimpan state utama dan menerima command dari dashboard/API.

Komponen:

- `web`: dashboard Next.js.
- `api`: REST API, auth, project/app/deployment/domain management.
- `postgres`: source of truth metadata.
- `redis` atau `nats`: queue, locks, ephemeral events.
- `registry`: image storage internal atau managed registry.
- `object storage`: archive logs, artifacts, dan upload assets nanti.

Tanggung jawab:

- Validasi request user.
- Menulis deployment job.
- Menyimpan audit log.
- Menyimpan state app, release, instance, route, domain, quota, dan usage.
- Tidak menjalankan container user secara langsung.

### Build Plane

Build plane mengubah source code menjadi image.

Komponen:

- `builder-worker`: consume build jobs dari queue.
- `buildkitd-rootless`: build engine utama.
- `registry cache`: cache layer image.
- optional `source-fetcher`: clone Git/source artifact dengan credential terbatas.

Strategi build:

- Gunakan BuildKit rootless sebagai default.
- Hindari DinD untuk build reguler.
- Pakai registry cache agar rebuild cepat.
- Set timeout per build.
- Limit CPU, memory, network, dan disk build.
- Simpan build logs streaming ke database dan archive jangka panjang ke object storage.

DinD boleh dipakai hanya untuk CI/test ephemeral yang eksplisit butuh nested Docker, bukan jalur utama production deploy.

### Runtime Plane

Runtime plane menjalankan container aplikasi user.

Komponen:

- `runtime-agent`: agent di setiap node.
- `docker-socket-proxy`: bila runtime awal masih memakai Docker Engine.
- `docker-engine` atau `containerd`: runtime container.
- `app containers`: container aplikasi user.
- `node network`: network internal per node/project/app.

Strategi runtime awal:

```txt
runtime-agent -> docker-socket-proxy -> Docker Engine
```

Strategi runtime matang:

```txt
runtime-agent -> containerd API
```

Aturan penting:

- Jangan mount raw `/var/run/docker.sock` langsung ke worker umum.
- Worker build dan runtime agent harus dipisah tanggung jawabnya.
- Runtime agent hanya menerima command terkontrol dari API/scheduler.
- Set CPU, memory, restart policy, log limit, dan network isolation per app.

### Edge Plane

Edge plane menerima traffic publik dan mengarahkan ke app container yang healthy.

Komponen:

- Traefik, Caddy, atau Envoy.
- Wildcard domain platform.
- Custom domain + TLS automation.
- Routing target store.

Routing model:

```txt
domain/app path -> routing target -> runtime node -> healthy container endpoint
```

Untuk fase awal, router bisa membaca Postgres. Untuk scale lebih baik, router membaca cache/service discovery yang diupdate oleh API/runtime agent.

## Deployment Flow

```txt
1. User klik deploy.
2. API validasi project, quota, dan permission.
3. API membuat deployment + detection/build job.
4. Builder worker mengambil job dari queue.
5. Builder clone/fetch source.
6. Builder menjalankan source detection.
7. Builder memilih build strategy.
8. Builder build image via Dockerfile atau generated build plan.
9. Builder push image ke registry.
10. API/scheduler memilih runtime node.
11. Runtime agent pull image dan create green container.
12. Runtime agent menjalankan health check.
13. Jika healthy, route switch ke green.
14. Blue container ditahan sementara untuk rollback.
15. Deployment ditandai success, logs/metrics disimpan.
```

## Source Detection and Auto Build

Platform harus bisa deploy otomatis seperti Zeabur: user cukup connect repo, lalu sistem mendeteksi bahasa/framework, memilih build strategy, dan membuat image runnable. Dockerfile tetap dihormati jika user sudah menyediakannya.

Detection order:

```txt
1. Dockerfile explicit
2. paas.yml / paas.yaml explicit config
3. Framework-specific files
4. Package manager lockfiles
5. Language manifest files
6. Static site fallback
7. Manual configuration required
```

Prinsip:

- Jika repo punya `Dockerfile`, pakai Dockerfile tersebut sebagai default.
- Jika repo punya `paas.yml`, config itu override auto detection.
- Jika tidak ada Dockerfile, generate build plan berbasis bahasa/framework.
- Build plan harus disimpan sebagai snapshot di release agar reproducible.
- User bisa edit build command, start command, env, port, dan health check setelah detection.
- Detection harus deterministic dan menghasilkan alasan yang bisa dilihat user.

Detection output:

```txt
runtime
framework
package_manager
build_strategy
build_command
start_command
install_command
output_directory
internal_port
health_check_path
confidence_score
detection_reasons
```

Build strategy priority:

| Condition | Strategy |
| --- | --- |
| `Dockerfile` exists | Build with user Dockerfile |
| `paas.yml` exists | Build from explicit PaaS config |
| `package.json` + Next.js | Generated Next.js image |
| `package.json` + Vite/React | Generated static/Node image |
| `package.json` + Express/Nest/Fastify | Generated Node server image |
| `go.mod` | Generated Go image |
| `requirements.txt`/`pyproject.toml` | Generated Python image |
| `Cargo.toml` | Generated Rust image |
| `pom.xml`/`build.gradle` | Generated Java image |
| `index.html` only | Static site image |
| Unknown | Ask user for manual config |

Generated image strategy:

- Prefer BuildKit with generated Dockerfile frontend.
- Do not write generated Dockerfile into the user repository.
- Store generated build recipe in `application_releases`.
- Use language-specific base images pinned by major version.
- Use lockfiles for deterministic installs.
- Cache dependencies by package manager and lockfile hash.

Examples:

```txt
Node Next.js:
  install: npm ci / pnpm install --frozen-lockfile / yarn install --frozen-lockfile
  build: npm run build
  start: npm run start
  port: 3000

Go:
  build: go build -o /out/server ./...
  start: /app/server
  port: 8080 fallback unless configured by app settings

Static:
  build: optional framework build
  start: nginx/caddy static server
  port: 80
```

Detection should run before build and must fail gracefully:

- High confidence: auto deploy.
- Medium confidence: auto deploy but show editable recommendation.
- Low confidence: require user confirmation.
- Unknown: show manual setup form.

## Beginner-Friendly Product Experience

Target user tidak harus paham Docker, port, reverse proxy, build image, atau runtime. Dashboard harus memandu user dari repo sampai app live dengan istilah sederhana dan default yang aman.

Detail roadmap UX ada di [`guided-experience-roadmap.md`](guided-experience-roadmap.md). Bagian ini merangkum kebutuhan yang berpengaruh langsung ke desain infra dan workflow deploy.

### Deploy Wizard

Flow utama untuk user awam:

```txt
1. Connect GitHub/GitLab.
2. Pilih repository.
3. Platform menjalankan source detection.
4. Platform menampilkan hasil detection dalam bahasa sederhana.
5. User mengisi environment variables yang dibutuhkan.
6. User klik Deploy.
7. Platform menampilkan progress build/deploy.
8. Jika sukses, tampilkan URL live.
9. Jika gagal, tampilkan ringkasan error yang mudah dipahami.
```

Wizard rules:

- Advanced settings collapsed by default.
- Tampilkan command hasil detection, tetapi jangan paksa user mengerti semuanya.
- Berikan tombol edit untuk build command, start command, port, dan health check.
- Simpan pilihan user sebagai app config untuk deploy berikutnya.
- Jangan lanjut deploy jika required env belum diisi.

### Environment Variables

Platform tidak membaca isi file `.env`, `.env.example`, `.env.sample`, atau `.env.template`. Ini keputusan trust: user harus yakin PaaS tidak menginspeksi file yang sering berisi API key, token, atau secret.

Behavior:

- User mengisi environment variables secara manual di dashboard.
- Platform hanya membuat env otomatis dari service yang dibuat di platform sendiri, misalnya one-click PostgreSQL/Redis.
- Secret value selalu masked setelah disimpan.
- Masking secret setelah disimpan.
- Jangan pernah mencetak key/value secret ke logs.
- Berikan one-click inject untuk database/service yang dibuat di platform.

Example:

```txt
DATABASE_URL    generated from PostgreSQL service
JWT_SECRET      generated secret
APP_ENV         manual plain variable
STRIPE_SECRET   manual secret variable
```

### Human-Friendly Errors

Build logs tetap tersedia, tetapi user awam butuh ringkasan.

Error output ideal:

```txt
Build gagal saat install dependency.
Kemungkinan penyebab:
- package-lock.json tidak sesuai dengan package.json
- dependency private membutuhkan token
- versi Node tidak cocok

Langkah yang bisa dicoba:
- cek lockfile
- set NPM_TOKEN di Environment
- ubah Node version di Build Settings
```

Error system should provide:

- short summary.
- root cause guess.
- highlighted log lines.
- suggested fix.
- link to build settings/env settings.
- AI troubleshooting button later.

V1 implementation:

- Worker classifies deployment failures into `SOURCE_FETCH_FAILED`, `SOURCE_DETECTION_FAILED`, `BUILD_FAILED`, `CONTAINER_START_FAILED`, `HEALTH_CHECK_FAILED`, `DEPLOYMENT_CANCELLED`, or `DEPLOYMENT_FAILED`.
- Deployment metadata stores `error_summary`.
- Final worker error log uses the readable summary as `message`.
- Raw technical error remains in log metadata as `raw_error`.
- Suggested fixes are generic and do not inspect secret files such as `.env*`.

### Templates and Starters

Untuk user non-teknis, platform harus punya template one-click.

Initial templates:

- Next.js app.
- Static site.
- Express API.
- Go API.
- Python FastAPI.
- Laravel.
- WordPress.
- PostgreSQL.
- Redis.

Template deploy should create:

- app/service.
- default env.
- build/start config.
- optional database dependency.
- first deployment.

### One-Click Services

User harus bisa menambahkan dependency tanpa manual connection string.

Initial services:

- PostgreSQL.
- Redis.
- MySQL later.
- Object storage later.

Flow:

```txt
Add PostgreSQL
  -> create service
  -> generate credentials
  -> inject DATABASE_URL into selected app
  -> redeploy/restart app if needed
```

### Domain Wizard

Domain UI harus memberi instruksi DNS yang copy-paste friendly.

Example:

```txt
Type: CNAME
Name: api
Value: edge.paas.id
```

Domain wizard states:

- waiting for DNS.
- DNS detected.
- SSL provisioning.
- SSL active.
- failed with explanation.

Actions:

- Copy DNS record.
- Check DNS.
- Enable SSL.
- Open domain.

### Release Safety

User awam harus merasa aman saat deploy.

Required features:

- release history.
- rollback button.
- last known good release.
- deploy failed does not break current live app.
- health check visible.
- restart app button.
- clear live URL.

### Project Checklist

Dashboard project home should show setup checklist:

```txt
[ ] Repository connected
[ ] Framework detected
[ ] Environment variables set
[ ] First deployment complete
[ ] Domain connected
[ ] SSL active
```

Checklist harus clickable dan membawa user ke step yang benar.

## Default Deploy Strategy: Blue-Green

Blue-green menjadi default karena rollback sederhana dan cocok untuk single-node maupun multi-node.

```txt
current release = blue
new release = green
green container start
green health check pass
router switch blue -> green
blue retained for rollback window
blue stopped after retention
```

Failure behavior:

- Build gagal: deployment `failed`, route tetap ke release lama.
- Green gagal health check: deployment `failed`, route tetap ke blue.
- Route switch gagal: rollback target ke blue.
- Runtime node gagal: scheduler coba node lain jika quota dan policy mengizinkan.

Rolling dan canary disiapkan sebagai strategi berikutnya, tetapi bukan default awal.

## Queue and Worker Scale

Queue awal bisa memakai Redis Streams. Jika throughput dan durability meningkat, pindah ke NATS JetStream.

Job types:

- `detect.source`
- `build.image`
- `deploy.release`
- `verify.domain`
- `collect.metrics`
- `cleanup.release`
- `rotate.secret`

Worker controls:

- Max concurrent builds global.
- Max concurrent builds per user.
- Max concurrent builds per project.
- Job timeout.
- Retry policy berbasis error type.
- Priority untuk paid plan atau internal maintenance.
- Dead-letter queue untuk job yang gagal berulang.

## Scheduling Strategy

Scheduler memilih runtime node berdasarkan:

- Region.
- Available CPU.
- Available memory.
- Disk pressure.
- Existing app affinity.
- Project quota.
- Node health.
- Container count.
- Recent failure rate.

Output scheduler adalah target runtime:

```txt
deployment_id
release_id
runtime_node_id
image_ref
resource_limits
env_refs
network_policy
health_check
```

## Multi-Tenancy and Isolation

Minimum isolation:

- Container per app release.
- Network per app/project.
- CPU/memory limits.
- Log size limits.
- Non-root runtime jika image mendukung.
- Drop Linux capabilities yang tidak perlu.
- Secret tidak disimpan plaintext.
- Worker credential scoped per job.

Next-level isolation:

- gVisor/Kata/Firecracker untuk plan tertentu atau workload tidak dipercaya.
- Dedicated runtime node untuk tenant besar.
- Per-project registry namespace.
- Per-project egress policy.

## Data Model Additions

Tabel yang perlu disiapkan berikutnya:

- `build_jobs`: queue mirror dan audit status build.
- `runtime_nodes`: node capacity, labels, region, health.
- `application_releases`: image ref, config snapshot, release status.
- `source_detections`: detected runtime/framework/build plan and confidence.
- `container_instances`: runtime node, container id, release id, health.
- `routing_targets`: app/domain route ke release/container aktif.
- `resource_quotas`: limit user/project.
- `project_usage`: usage aggregate untuk billing dan quota.
- `deployment_artifacts`: image digest, SBOM, build logs archive.
- `audit_events`: aksi user dan system.

V1 foundation migration:

- `0002_source_detections.sql` stores detection results from API preview and worker deploy.
- `0003_scale_out_foundation.sql` prepares `build_jobs`, `runtime_nodes`, `application_releases`, `container_instances`, and `routing_targets`.
- Existing worker can keep using the current local Docker flow while these tables become the contract for queue workers, runtime agents, blue-green releases, and router switching.

## Observability

Wajib sejak awal:

- Build logs streaming.
- Deployment logs streaming.
- App logs collection.
- Worker health.
- Runtime node health.
- Container health.
- Deployment duration.
- Build queue depth.
- Failed job reason.
- Route switch events.
- Audit events.

Metrics penting:

- Queue latency.
- Build duration by runtime/language.
- Build cache hit ratio.
- Runtime node CPU/memory/disk.
- App request count/error rate.
- Health check failures.
- Deployment success rate.

## Security Baseline

- API semua command deployment harus lewat auth dan project access check.
- Runtime agent hanya menerima command signed/internal.
- Jangan expose Docker API ke public network.
- Pakai `docker-socket-proxy` jika masih memakai Docker Engine.
- BuildKit rootless untuk build reguler.
- Secret encryption at rest.
- Env secret direferensikan, bukan disalin sembarangan ke logs.
- Sanitize build/app logs dari secret umum.
- Pull image by digest untuk release immutable.
- Audit log untuk deploy, rollback, domain verify, secret update.

## Local to Production Path

### Phase 0: Local Demo

- Docker Compose Postgres/Redis.
- API, worker, router, web berjalan lokal.
- Worker polling deployment pending.
- Worker build/run container lokal.

### Phase 1: Single VPS Serious MVP

- Docker Compose untuk control plane.
- BuildKit rootless service.
- Docker registry internal.
- Traefik/Caddy edge proxy.
- Runtime agent lokal.
- Blue-green deployment.
- Redis Streams queue.

### Phase 2: Multi-Node

- Satu control plane.
- Banyak runtime node.
- Banyak builder worker.
- Scheduler memilih runtime node.
- Registry dan Postgres mulai managed/dedicated.
- Router/service discovery lebih real-time.

### Phase 3: Multi-Region and Strong Isolation

- Runtime node per region.
- Regional edge.
- Per-tenant stronger isolation.
- Canary deploy.
- Advanced metering dan autoscaling.

## Implementation Priorities

1. Ubah worker dari polling DB menjadi queue job model.
2. Tambah source detection dan generated build plan.
3. Tambah deploy wizard dan source detection UI.
4. Tambah manual env manager dan one-click service env injection.
5. Tambah human-friendly error summary.
6. Tambah `build_jobs`, `runtime_nodes`, `application_releases`, `source_detections`, dan `routing_targets`.
7. Pisahkan detection, build, dan runtime deploy step.
8. Tambah BuildKit rootless integration.
9. Tambah runtime agent interface.
10. Implement blue-green route switch dan rollback button.
11. Tambah one-click services untuk PostgreSQL/Redis.
12. Tambah domain wizard.
13. Tambah quota dan concurrency guard.
14. Tambah observability worker/node/deployment.

## Design Decisions

- Build default: BuildKit rootless.
- Runtime awal: Docker Engine lewat docker-socket-proxy/runtime-agent.
- Runtime lanjut: containerd lewat runtime-agent.
- Deploy default: blue-green.
- Queue awal: Redis Streams.
- Queue lanjut: NATS JetStream bila butuh durability/scale lebih kuat.
- DinD: bukan default production path.
