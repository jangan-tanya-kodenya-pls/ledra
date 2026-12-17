# Panduan Deployment Produksi (Docker + Caddy HTTPS)

> Kembali ke [Index Dokumentasi](README.md).

Panduan menjalankan stack Golang Blockchain di server produksi dengan biaya minimal (1 VPS 1–2 GB RAM + reverse proxy HTTPS **Caddy**), tanpa membawa kunci dev ke dalam image Docker.

---

## 1. File Produksi yang Tersedia

| File | Fungsi |
|---|---|
| `deployments/Dockerfile.prod` | Multi-stage image (`golang:1.27-alpine` → `alpine:3.22`) tanpa secret dev & tanpa `genesis.json`; binary dikompilasi dengan `-trimpath -ldflags="-s -w"`, berjalan sebagai user non-root `app` |
| `docker-compose.prod.yml` | Orkestrasi `caddy`, `postgres`, `node1`–`node3`, `api`, `worker`, dan opsional `mockbank` (`--profile mockbank`), lengkap dengan `read_only`, `cap_drop: ALL`, `no-new-privileges`, batas memori (`mem_limit`), dan log rotation (`10m` x 3) |
| `deployments/Caddyfile` | Reverse proxy TLS/HTTPS otomatis (Let's Encrypt) ke `api:8080` + security headers |
| `deployments/prod/*.example` | Template seluruh file konfigurasi env produksi |
| `scripts/init-prod.sh` | Generator otomatis `deployments/prod/{.env.prod,common.env,api.env,worker.env,mockbank.env,node1..3.env,genesis.json}` dengan kunci Ed25519 dan secret acak (`chmod 600`) |

---

## 2. Langkah Deploy di Server (Ubuntu / Debian)

### 2.1 Prasyarat & Firewall
1. Arahkan DNS A-record domain API Anda (mis. `api.example.com`) ke IP publik VPS.
2. Buka hanya port yang diperlukan:
   ```bash
   sudo ufw allow 22/tcp
   sudo ufw allow 80/tcp
   sudo ufw allow 443/tcp
   sudo ufw allow 443/udp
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
  --cors https://app.example.com \
  --dns-resolver <IP-VPS-ANDA>:15353
```

Catat password awal `admin` dan `auditor` yang dicetak di terminal, lalu sesuaikan `deployments/prod/worker.env` jika sudah menggunakan adapter bank nyata (`BANK_BASE_URL` dan `BANK_API_KEY`).

### 2.3 Jalankan `dnsseed` & Stack Docker Produksi
1. Pastikan service `dnsseed` berjalan dan mem-bootstrap IP VPS (`-bootstrapIPs <IP-VPS-ANDA>`):
   ```bash
   # Di direktori dnsseed:
   go run . -dnsPort 15353 -p2pPort 9001 -bootstrapIPs <IP-VPS-ANDA>
   ```
2. Jalankan stack produksi:
   ```bash
   # Tanpa mockbank (jika BANK_BASE_URL memakai bank adapter eksternal):
   make prod-up

   # Atau sertakan mockbank untuk staging / demo juri:
   docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod --profile mockbank up -d --build
   ```

> **Mode Tertutup 1 VPS:** Jika tidak akan ada node eksternal yang bergabung, Anda bisa mengisi `NODE_BIND=127.0.0.1` di `deployments/prod/.env.prod` agar port `9001–9003` tidak terbuka ke internet.

---

## 3. Verifikasi & Operasional

- **Cek status seluruh container:**
  ```bash
  docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod ps
  ```
- **Cek readiness API melalui HTTPS:**
  ```bash
  curl -sf https://api.example.com/readyz
  curl -sf https://api.example.com/api/v1/explorer/nodes
  ```
- **Backup berkala yang wajib dijadwalkan:**
  - Volume `pgdata` (`pg_dump` database `api`)
  - Volume `uploads` (`/data/uploads`)
  - Volume `node1blocks` (`nc*.dat` dan `consensus-lock.json`) serta `deployments/prod/genesis.json`
