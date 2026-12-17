# Panduan Deployment Produksi (Docker + Nginx HTTPS 443 + Certbot)

> Kembali ke [Index Dokumentasi](README.md).

Panduan menjalankan stack Golang Blockchain di server produksi dengan biaya minimal (1 VPS 1–2 GB RAM + reverse proxy **Nginx** pada port `80`/`443` menuju `api:8080` + sertifikat TLS otomatis dari **Certbot** Let's Encrypt), tanpa membawa kunci dev ke dalam image Docker.

---

## 1. File Produksi yang Tersedia

| File | Fungsi |
|---|---|
| `deployments/Dockerfile.prod` | Multi-stage image (`golang:1.27-alpine` → `alpine:3.22`) tanpa secret dev & tanpa `genesis.json`; binary dikompilasi dengan `-trimpath -ldflags="-s -w"`, berjalan sebagai user non-root `app` |
| `docker-compose.prod.yml` | Orkestrasi `nginx` (port `80`/`443`), `certbot` (`certbot/certbot:v3.2.0` untuk auto-renew tiap 12 jam), `postgres`, `node1`–`node3`, `api`, `worker`, dan opsional `mockbank` (`--profile mockbank`), lengkap dengan volume `certbot_www`/`certbot_conf`, `read_only`, `no-new-privileges`, batas memori (`mem_limit`), dan log rotation (`10m` x 3) |
| `deployments/nginx/entrypoint.sh` | Entrypoint Nginx: otomatis memakai mode HTTP-only (`80`) sebelum sertifikat terbit (agar ACME HTTP-01 challenge bisa berjalan), otomatis beralih ke HTTPS (`443`) + redirect HTTP→HTTPS setelah sertifikat ada, dan me-reload Nginx setiap 6 jam |
| `deployments/nginx/http.conf.template` | Konfigurasi HTTP port `80` (ACME challenge `/.well-known/acme-challenge/` + proxy sementara ke `api:8080`) |
| `deployments/nginx/https.conf.template` | Konfigurasi HTTPS port `443` (TLSv1.2/TLSv1.3, HTTP/2, HSTS, security headers, upload maks `15m`, gzip) + port `80` untuk ACME challenge, `/healthz`, dan redirect `301` ke HTTPS |
| `deployments/prod/*.example` | Template seluruh file konfigurasi env produksi |
| `scripts/init-prod.sh` | Generator otomatis `deployments/prod/{.env.prod,common.env,api.env,worker.env,mockbank.env,node1..3.env,genesis.json}` dengan kunci Ed25519 dan secret acak (`chmod 600`) |
| `scripts/init-certbot.sh` | Penerbitan sertifikat Let's Encrypt pertama kali melalui webroot Nginx lalu me-restart `nginx` agar port `443` langsung aktif |

---

## 2. Langkah Deploy di Server (Ubuntu / Debian)

### 2.1 Prasyarat & Firewall
1. Arahkan DNS A-record domain API Anda (mis. `api.example.com`) ke IP publik VPS sebelum meminta sertifikat Let's Encrypt.
2. Buka hanya port yang diperlukan:
   ```bash
   sudo ufw allow 22/tcp
   sudo ufw allow 80/tcp
   sudo ufw allow 443/tcp
   # Buka port P2P/DNS seed HANYA jika validator/observer eksternal akan bergabung:
   # sudo ufw allow 9001:9003/tcp
   # sudo ufw allow 15353/udp
   sudo ufw enable
   ```
   *(Port `5432` Postgres, `8080` API, `8081` worker, dan `8090` mockbank tidak dipublikasikan ke host di `docker-compose.prod.yml`.)*

### 2.2 Generate Kunci & Env Produksi
Jalankan satu kali di VPS (tidak perlu meng-commit hasil generate; `deployments/prod/*.env` dan `genesis.json` otomatis diabaikan oleh `.gitignore` dan `.dockerignore`):

```bash
./scripts/init-prod.sh \
  --domain api.example.com \
  --email ops@example.com \
  --cors https://app.example.com \
  --dns-resolver <IP-VPS-ANDA>:15353
```

Catat password awal `admin` dan `auditor` yang dicetak di terminal, lalu sesuaikan `deployments/prod/worker.env` jika sudah menggunakan adapter bank nyata (`BANK_BASE_URL` dan `BANK_API_KEY`).

### 2.3 Jalankan `dnsseed`, Stack Docker, & Terbitkan Sertifikat TLS
1. Pastikan service `dnsseed` berjalan dan mem-bootstrap IP VPS (`-bootstrapIPs <IP-VPS-ANDA>`):
   ```bash
   # Di direktori dnsseed:
   go run . -dnsPort 15353 -p2pPort 9001 -bootstrapIPs <IP-VPS-ANDA>
   ```
2. Jalankan stack produksi (pada start awal tanpa sertifikat, `nginx` otomatis menyala di port `80` agar ACME challenge bisa diakses):
   ```bash
   # Tanpa mockbank (jika BANK_BASE_URL memakai bank adapter eksternal):
   make prod-up

   # Atau sertakan mockbank untuk staging / demo juri:
   docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod --profile mockbank up -d --build
   ```
3. Terbitkan sertifikat Let's Encrypt dan aktifkan HTTPS di port `443`:
   ```bash
   # Uji dulu dengan Let's Encrypt staging (opsional, agar aman dari rate-limit):
   ./scripts/init-certbot.sh --staging

   # Setelah DNS & challenge dipastikan sukses, terbitkan sertifikat produksi:
   make prod-certbot
   # (atau jika sebelumnya memakai --staging, jalankan: ./scripts/init-certbot.sh --force-renewal)
   ```
   Setelah sertifikat tersimpan di volume `certbot_conf`, container `certbot` akan menjalankan `certbot renew` otomatis setiap 12 jam, dan `nginx` otomatis me-reload konfigurasi tiap 6 jam.

> **Mode Tertutup / Tanpa Domain Publik:** Jika hanya menguji di `localhost` atau tidak memakai domain publik, cukup jalankan `./scripts/init-prod.sh` tanpa `--email` dan lewati langkah `init-certbot.sh` — `nginx` akan tetap melayani API melalui HTTP port `80`. Untuk mode tertutup 1 VPS, isi `NODE_BIND=127.0.0.1` di `deployments/prod/.env.prod` agar port `9001–9003` tidak terbuka ke internet.

---

## 3. Verifikasi & Operasional

- **Cek status seluruh container:**
  ```bash
  docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod ps
  ```
- **Cek readiness API melalui HTTPS (port 443):**
  ```bash
  curl -sf https://api.example.com/readyz
  curl -sf https://api.example.com/api/v1/explorer/nodes
  ```
- **Cek status & kedaluwarsa sertifikat Certbot:**
  ```bash
  docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod run --rm --entrypoint certbot certbot certificates
  ```
- **Backup berkala yang wajib dijadwalkan:**
  - Volume `pgdata` (`pg_dump` database `api`)
  - Volume `uploads` (`/data/uploads`)
  - Volume `node1blocks` (`nc*.dat` dan `consensus-lock.json`) serta `deployments/prod/genesis.json`
  - Volume `certbot_conf` (`/etc/letsencrypt`, opsional agar tidak perlu terbit ulang saat migrasi VPS)
