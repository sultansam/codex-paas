# PaaS Indonesia Monorepo

Starter monorepo untuk platform PaaS developer-first Indonesia: dashboard Next.js, backend Go, deployment worker Go, PostgreSQL, Redis, dan Docker-based local infrastructure.

## Aplikasi Kalkulator Setoran Pempek

App web di `apps/web` sekarang berisi kalkulator setoran pempek keliling yang siap deploy sebagai service Next.js. Data laporan harian disimpan ke PostgreSQL melalui API route Next.js:

- `GET /api/reports` untuk mengambil semua laporan.
- `POST /api/reports` untuk menyimpan laporan harian.
- `DELETE /api/reports?id={id}` untuk menghapus satu laporan.
- `DELETE /api/reports?all=true` untuk menghapus semua laporan.
- `GET /api/health` untuk health check database.

Schema database ada di `infra/migrations/0004_pempek_reports.sql`. API juga menjalankan `create table if not exists` saat service hidup, jadi deploy pertama tetap bisa membuat tabel otomatis selama user database punya izin `create table`.

### Deploy Zeabur

Set environment variable di service web Zeabur:

```txt
DATABASE_URL=postgresql://USER:PASSWORD@HOST:PORT/DATABASE
DATABASE_POOL_MAX=5
DATABASE_SSL=false
```

Jangan commit credential database ke repository. Simpan connection string hanya di environment Zeabur.

Rekomendasi build settings untuk service web:

```txt
Root directory: apps/web
Install command: npm install
Build command: npm run build
Start command: npm run start
Node.js: >=20.9.0
```

Jika deploy dari root monorepo, gunakan:

```txt
Install command: npm install
Build command: npm --workspace @paas/web run build
Start command: npm --workspace @paas/web run start
```

## Struktur

```txt
apps/
  api/        # Core REST API in Go
  worker/     # Deployment worker in Go
  router/     # Local reverse proxy to running app containers
  web/        # Next.js dashboard
docs/         # Architecture, API design, ERD
infra/
  migrations/ # PostgreSQL migrations
packages/
  shared/     # Shared contracts/types later
```

## Architecture Docs

- [`docs/infra-architecture-v1.md`](docs/infra-architecture-v1.md): rencana infra multi-tenant, BuildKit, runtime agent, queue, scheduler, dan blue-green deploy.
- [`docs/guided-experience-roadmap.md`](docs/guided-experience-roadmap.md): roadmap UX agar user awam bisa deploy tanpa paham Docker/infra.
- [`docs/api-design.md`](docs/api-design.md): kontrak REST API.
- [`docs/erd.md`](docs/erd.md): ERD dan schema PostgreSQL.

## Local Development

1. Jalankan database dan Redis:

```bash
docker compose -f infra/docker-compose.yml up -d postgres redis
```

2. Jalankan API:

```bash
cd apps/api
go run ./cmd/api
```

3. Jalankan worker:

```bash
cd apps/worker
go run ./cmd/worker
```

4. Jalankan router:

```bash
cd apps/router
go run ./cmd/router
```

5. Jalankan web dashboard:

```bash
cd apps/web
npm install
npm run dev
```

Dashboard memiliki tombol `Run Demo Deploy` yang akan memanggil API lokal untuk:

```txt
register demo user -> create project -> create application -> trigger deployment -> poll deployment logs
```

Pastikan API dan worker sedang berjalan saat mencoba tombol itu. Demo deploy sekarang mengirim `source_path=examples/go-hello-app`, sehingga worker akan mencoba build dan run Docker container lokal jika Docker daemon tersedia.

Worker akan polling deployment dengan status `pending` setiap 2 detik. Untuk saat ini worker menjalankan lifecycle dummy:

```txt
pending -> building -> deploying -> success
```

Setiap deployment akan melewati step:

```txt
clone -> build -> deploy -> verify
```

dan worker akan menulis progress ke `deployment_logs`.

## Service URLs

- Web: `http://localhost:3000`
- API: `http://localhost:8080`
- API health: `http://localhost:8080/healthz`
- Worker health: `http://localhost:8090/healthz`
- Router health: `http://localhost:8088/healthz`
- App route: `http://localhost:8088/apps/{application_id}`
- PostgreSQL: `localhost:15432`
- Redis: `localhost:6379`

## API Quickstart

Register:

```bash
curl -s http://localhost:8080/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"dev@example.com","password":"SecurePass123","full_name":"Nama Developer","timezone":"Asia/Jakarta"}'
```

Login:

```bash
curl -s http://localhost:8080/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"dev@example.com","password":"SecurePass123"}'
```

Create project:

```bash
curl -s http://localhost:8080/v1/projects \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -d '{"name":"warung-api","description":"Backend API","git_url":"https://github.com/example/warung-api.git","default_branch":"main","deployment_strategy":"rolling"}'
```

Create application:

```bash
curl -s http://localhost:8080/v1/projects/$PROJECT_ID/applications \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -d '{"name":"api","runtime":"go","build_command":"go build -o server ./cmd/api","start_command":"./server","health_check_path":"/healthz","ports":[{"internal":8080,"external":80,"protocol":"http"}]}'
```

List applications:

```bash
curl -s http://localhost:8080/v1/projects/$PROJECT_ID/applications \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

Preview source detection:

```bash
curl -s http://localhost:8080/v1/projects/$PROJECT_ID/source-detections \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -d '{"application_id":"'$APPLICATION_ID'","source_path":"examples/go-hello-app"}'
```

Preview generated build detection without Dockerfile:

```bash
curl -s http://localhost:8080/v1/projects/$PROJECT_ID/source-detections \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -d '{"application_id":"'$APPLICATION_ID'","source_path":"examples/go-autodetect-app"}'
```

Source detection intentionally does not read `.env*` files. Environment variables are configured manually or injected from platform-managed services.

Trigger deployment:

```bash
curl -s http://localhost:8080/v1/projects/$PROJECT_ID/deployments \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -d '{"application_id":"'$APPLICATION_ID'","branch":"main","commit_sha":"dev-local","commit_message":"Initial deployment","source_path":"examples/go-hello-app"}'
```

Untuk menguji generated Dockerfile path, ganti `source_path` menjadi `examples/go-autodetect-app`.

View deployment detail:

```bash
curl -s http://localhost:8080/v1/projects/$PROJECT_ID/deployments/$DEPLOYMENT_ID \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

View deployment logs:

```bash
curl -s http://localhost:8080/v1/projects/$PROJECT_ID/deployments/$DEPLOYMENT_ID/logs \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

Register custom domain:

```bash
curl -s http://localhost:8080/v1/projects/$PROJECT_ID/domains \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -d '{"application_id":"'$APPLICATION_ID'","domain":"api.example.id","validation_method":"dns"}'
```

Verify custom domain:

```bash
curl -s -X POST http://localhost:8080/v1/projects/$PROJECT_ID/domains/$DOMAIN_ID/verify \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

## Fokus MVP v0.1

1. Auth dan user session.
2. Project dan application CRUD.
3. Trigger deployment.
4. Build Docker image.
5. Run container di worker.
6. Default public URL via reverse proxy.
7. Deployment logs dan application logs.
8. AI log troubleshooting sederhana.
