# Guided Experience Roadmap

Dokumen ini menjadi pegangan agar PaaS Indonesia mudah digunakan oleh orang awam. Targetnya: user bisa deploy aplikasi tanpa memahami Docker, port, reverse proxy, runtime, registry, atau detail infra.

## Product Principle

User flow utama harus terasa seperti:

```txt
Connect repo -> platform detect -> isi env jika perlu -> Deploy -> app live
```

Semua fitur teknis tetap tersedia, tetapi default UI harus memandu user dengan bahasa sederhana, rekomendasi otomatis, dan tombol aksi yang jelas.

## 1. Onboarding Deploy Wizard

Wizard adalah jalur utama untuk deploy pertama.

Flow:

```txt
1. Connect GitHub/GitLab.
2. Pilih repository.
3. Pilih branch.
4. Platform menjalankan source detection.
5. Platform menampilkan hasil detection.
6. User mengisi env yang dibutuhkan.
7. User review build/start settings.
8. User klik Deploy.
9. Platform menampilkan progress.
10. Jika sukses, tampilkan live URL.
```

UI requirements:

- Satu step per layar agar user tidak kewalahan.
- Advanced settings collapsed.
- Tampilkan status dengan bahasa manusia: `Detecting framework`, `Preparing build`, `Deploying container`, `Checking health`.
- Berikan pilihan `Use recommended settings` sebagai default.
- Simpan progress wizard agar refresh tidak mengulang dari awal.
- Sediakan `Back` dan `Edit` tanpa kehilangan data.

Detection summary example:

```txt
Framework detected: Next.js
Package manager: npm
Build command: npm run build
Start command: npm run start
Port: 3000
Confidence: High
```

## 2. Source Detection UI

Detection engine harus punya UI yang menjelaskan hasilnya.

Output yang ditampilkan:

- Runtime.
- Framework.
- Package manager.
- Install command.
- Build command.
- Start command.
- Output directory.
- Internal port.
- Health check path.
- Confidence level.
- Detection reasons.

Rules:

- Jika ada `Dockerfile`, tampilkan `Using repository Dockerfile`.
- Jika ada `paas.yml`, tampilkan `Using project config`.
- Jika auto-generated, tampilkan `Recommended by source detection`.
- Jika confidence rendah, minta konfirmasi user sebelum deploy.
- Semua command bisa diedit di mode advanced.

## 3. Privacy-First Environment Variables

Platform harus membantu user mengelola env tanpa membaca file `.env*` dari repository. Banyak user menyimpan API key/token di file env, jadi membaca file tersebut akan merusak trust.

Sources:

- manual user input.
- template requirements yang kita definisikan sendiri.
- one-click service injection dari service yang dibuat platform.
- failed build/runtime hints tanpa membaca isi file env.

Behavior:

- Jangan membaca `.env`, `.env.example`, `.env.sample`, atau `.env.template`.
- User menambahkan key/value env secara manual.
- User memilih tipe `plain` atau `secret`.
- Platform boleh generate secret untuk key yang user minta, misalnya `JWT_SECRET`.
- Platform boleh inject `DATABASE_URL` dari one-click PostgreSQL.
- Jangan tampilkan secret value setelah tersimpan.
- Jangan tulis secret key/value ke logs.

UI example:

```txt
DATABASE_URL       generated from PostgreSQL service
JWT_SECRET         generate secure value
APP_ENV            manual plain value
STRIPE_SECRET_KEY  secret value required
```

## 4. Human-Friendly Error Explanation

User harus dapat ringkasan error, bukan hanya log mentah.

Error view should include:

- Short summary.
- Where it failed: detection, install, build, deploy, health check, routing, domain, SSL.
- Likely cause.
- Highlighted log lines.
- Suggested fix.
- Link to relevant settings.
- `Ask AI to explain` action later.

Example:

```txt
Build failed during dependency install.

Likely cause:
- package-lock.json does not match package.json
- private npm package needs NPM_TOKEN
- Node version is incompatible

Try:
- update lockfile
- add NPM_TOKEN in Environment Variables
- change Node version in Build Settings
```

Error categories:

- `SOURCE_FETCH_FAILED`
- `DETECTION_FAILED`
- `MISSING_ENV`
- `DEPENDENCY_INSTALL_FAILED`
- `BUILD_COMMAND_FAILED`
- `START_COMMAND_FAILED`
- `PORT_NOT_LISTENING`
- `HEALTH_CHECK_FAILED`
- `ROUTE_SWITCH_FAILED`
- `DOMAIN_DNS_NOT_FOUND`
- `SSL_PROVISION_FAILED`

## 5. Templates and Starters

Templates membuat user bisa mulai tanpa repo sendiri.

Initial templates:

- Next.js app.
- React/Vite static app.
- Express API.
- Go API.
- Python FastAPI.
- Laravel.
- WordPress.
- Static HTML site.
- PostgreSQL service.
- Redis service.

Template behavior:

- Create app/service.
- Pre-fill build/start config.
- Create default env.
- Add database dependency if needed.
- Trigger first deployment.
- Show generated live URL.

Template metadata:

```txt
name
description
category
runtime
framework
default_env
required_services
build_plan
repository_template_url
```

## 6. One-Click Databases and Services

User harus bisa menambahkan dependency tanpa menyalin connection string manual.

Initial services:

- PostgreSQL.
- Redis.
- MySQL later.
- Object storage later.

Flow:

```txt
Add PostgreSQL
  -> choose project/app
  -> create database service
  -> generate credentials
  -> inject DATABASE_URL into app
  -> offer redeploy/restart
```

UX requirements:

- Tampilkan service status.
- Tampilkan connection string masked.
- Tombol `Copy connection string`.
- Tombol `Inject into app`.
- Tombol `Rotate password`.
- Warning sebelum delete service.

## 7. Domain Wizard

Custom domain harus bisa dipahami user non-infra.

Flow:

```txt
1. User input domain.
2. Platform validasi format domain.
3. Platform tampilkan DNS record.
4. User copy DNS record.
5. User klik Check DNS.
6. Platform verify DNS.
7. Platform provision SSL.
8. Domain active.
```

DNS UI example:

```txt
Type: CNAME
Name: api
Value: edge.paas.id
```

States:

- `waiting_for_dns`
- `dns_detected`
- `ssl_provisioning`
- `active`
- `failed`

Actions:

- Copy DNS record.
- Check DNS.
- Retry SSL.
- Open domain.
- Remove domain.

## 8. App Health UI

User harus langsung tahu kondisi app.

App page must show:

- Live URL.
- Current release.
- Last deployment status.
- Health status.
- Uptime.
- Runtime.
- Memory/CPU usage.
- Recent errors.
- Restart button.
- Rollback button.
- Open logs button.

Health states:

- `healthy`
- `starting`
- `degraded`
- `unhealthy`
- `not_deployed`
- `deploying`

Health explanation examples:

```txt
Healthy: app responded to /healthz in 42ms.
Starting: container is running, waiting for port 3000.
Unhealthy: health check failed 5 times.
```

## 9. Preset Build Config

Build config harus otomatis, tapi tetap bisa diedit.

Default visible fields:

- Framework.
- Runtime.
- Branch.
- Live URL.
- Deploy button.

Advanced build settings:

- Install command.
- Build command.
- Start command.
- Output directory.
- Root directory.
- Internal port.
- Health check path.
- Runtime version.
- Dockerfile path.

Rules:

- Jangan minta user isi port jika bisa dideteksi.
- Jangan minta Dockerfile jika generated build plan cukup.
- Tampilkan warning jika command kosong/tidak cocok.
- Simpan config per application.

## 10. Rollback and Release Safety

Deploy baru tidak boleh merusak release yang sedang live.

Required features:

- Release history.
- Last known good release.
- Rollback button.
- Current live release marker.
- Failed release marker.
- Deployment diff later.
- Blue-green retention window.

Rollback flow:

```txt
User clicks Rollback
  -> choose previous release
  -> route switches to selected release
  -> old release remains available briefly
  -> audit event stored
```

Rules:

- Build failure does not change live route.
- Health check failure does not change live route.
- Route switch failure rolls back automatically.
- Rollback should not rebuild image.

## 11. Usage, Quota, and Billing Clarity

Jika nanti komersial, user harus paham usage tanpa istilah rumit.

Show:

- Running apps.
- Databases.
- Storage used.
- Bandwidth used.
- Build minutes.
- Current plan.
- Remaining quota.
- Estimated monthly cost.

UX requirements:

- Warning before quota is exceeded.
- Soft limit message before hard failure.
- Explain which app/service uses the most resource.
- Recommend upgrade only when relevant.

## 12. Notifications

User harus diberi tahu saat hal penting terjadi.

Channels:

- Email.
- Discord webhook.
- Telegram later.
- WhatsApp later.

Events:

- Deployment success.
- Deployment failed.
- App unhealthy.
- Domain active.
- SSL failed.
- Quota near limit.
- Database backup completed/failed later.

Notification content:

- Project/app name.
- Event summary.
- Link to dashboard.
- Recommended action if any.

## 13. Project Checklist

Checklist membantu user melihat langkah yang belum selesai.

Checklist:

```txt
[ ] Repository connected
[ ] Framework detected
[ ] Environment variables set
[ ] First deployment complete
[ ] Live URL opened
[ ] Domain connected
[ ] SSL active
[ ] Database connected
[ ] Notifications configured
```

Rules:

- Checklist item clickable.
- Completed state automatic.
- Hide advanced items until relevant.
- Show next best action.

## 14. In-App Help

Bantuan harus muncul di konteks yang tepat, bukan dokumentasi panjang.

Examples:

- Tooltip untuk `Health check path`.
- Explanation untuk `Internal port`.
- Inline help untuk DNS CNAME.
- Empty state yang memberi aksi berikutnya.
- Short docs link di advanced settings.

Copywriting style:

- Singkat.
- Actionable.
- Hindari jargon.
- Jelaskan dampak, bukan definisi panjang.

## 15. Minimum Beginner-Friendly MVP

Urutan implementasi paling penting:

1. Deploy Wizard.
2. Source detection UI.
3. Manual env manager dan one-click service env injection.
4. Human-friendly error summary.
5. Release history + rollback.
6. Domain wizard.
7. One-click PostgreSQL/Redis.
8. Templates marketplace.
9. Usage/quota view.
10. Notifications.

## Data Model Additions

Tabel/fields yang mendukung guided experience:

- `source_detections`: result, confidence, reasons.
- `application_build_configs`: editable generated config.
- `environment_variables`: encrypted values, public/secret flag.
- `application_releases`: release history and rollback target.
- `service_instances`: one-click databases/services.
- `domain_verifications`: DNS and SSL state.
- `notification_channels`: user/project notification settings.
- `usage_records`: resource usage and billing data.
- `project_checklist_items`: setup progress state.
- `error_explanations`: classified errors and suggested fixes.

## Acceptance Criteria

Platform dianggap ramah untuk user awam jika:

- User bisa deploy repo Next.js tanpa menulis Dockerfile.
- User bisa deploy repo Go tanpa menulis Dockerfile.
- User bisa deploy static site tanpa config manual.
- User bisa menambah plain/secret env secara manual tanpa PaaS membaca file `.env*`.
- User mendapat ringkasan error saat build gagal.
- User bisa rollback tanpa terminal.
- User bisa add PostgreSQL dan inject `DATABASE_URL`.
- User bisa connect domain dengan instruksi DNS copy-paste.
- User tahu app live di URL mana.
- User tahu langkah berikutnya dari checklist.
