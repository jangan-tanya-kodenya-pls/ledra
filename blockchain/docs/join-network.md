# Panduan Bergabung sebagai Node Baru

> Kembali ke [Index Dokumentasi](README.md).

Panduan langkah demi langkah untuk menjalankan node baru di jaringan ini, sebagai **observer** (hanya sinkron & verifikasi) atau sebagai **validator** (langsung aktif setelah mendaftar on-chain tanpa menunggu voting persetujuan). Latar belakang desainnya ada di [architecture.md](architecture.md#jaringan-node-multi-lembaga--peer-discovery).

## 1. Pilih peran

| | Observer | Validator |
|---|---|---|
| Mengunduh dan memverifikasi seluruh chain | ya | ya |
| Membuat dan menandatangani blok | tidak | ya |
| Perlu `NODE_PRIVATE_KEY` | tidak | ya |
| Perlu persetujuan voting | tidak | tidak (langsung aktif saat tx join ter-commit) |
| Dampak ke jaringan | tidak ada | menaikkan kuorum |

Jalur validator adalah jalur observer ditambah dua langkah (daftar & verifikasi langsung aktif). Jadi **selalu mulai dari observer**, pastikan sinkron, baru mendaftar.

## 2. Prasyarat

- **`genesis.json` yang identik** dengan jaringan. Hash genesis diturunkan dari `chain_id` dan `genesis_time_ms`. Genesis berbeda berarti chain berbeda, dan blok dari peer akan ditolak.
- **Nilai `CHAIN_ID`** yang sama dengan `chain_id` di genesis.
- **Minimal satu alamat peer** yang bisa dijangkau dari mesin Anda (lihat bagian 5).
- **`NODE_API_KEY`**. Lihat bagian 7 untuk aturan kuncinya, karena ini menentukan apakah node Anda bisa berbicara dengan node lain.
- **Jam sistem akurat** (NTP aktif). Giliran leader dan validasi timestamp proposal bergantung pada jam. Blok dengan timestamp lebih dari 30 detik di depan jam validator penerima ditolak.
- **Port HTTP node (default 9000) bisa dijangkau dari peer lain**, kalau Anda ingin node lain mengirim blok dan relay tx ke Anda. Wajib untuk validator.
- Salah satu dari: **Go 1.27** (untuk `go build`) atau **Docker**.

## Jalan pintas: skrip otomatis untuk validator

`scripts/join-validator.sh` (Linux dan macOS; untuk Windows pakai versi Docker di bawah) menjalankan jalur validator dari awal: membaca konfigurasi DNS seed dari `deployments/dnsseed.env` (atau env/hardcode fallback), build, buat identitas, start node, tunggu sinkron, lalu langsung mendaftar menjadi validator aktif. Skrip ini bash murni (butuh `bash`, `curl`, `grep`, `sed`, dan `go` untuk build), dan aman dijalankan ulang: identitas tidak ditimpa dan apply tidak dikirim dua kali.

```bash
./scripts/join-validator.sh            # sama dengan: up. Nilai yang belum diset akan ditanyakan
./scripts/join-validator.sh status     # height, status Anda (member/none), anggota, kuorum
./scripts/join-validator.sh stop
```

Di terminal interaktif skrip menanyakan: ID node, port, `NODE_API_KEY`, alamat publik node ini, nama organisasi, dan file genesis. Konfigurasi DNS seed (`DNS_SEEDS`, `DNS_RESOLVER`, `DNS_SEED_PORTS`) dibaca otomatis dari `deployments/dnsseed.env` (bisa di-override lewat environment atau `$DATA_DIR/node.env`) tanpa ditanyakan berulang kali. Tiap pertanyaan punya default (alamat publik diisi IP LAN yang terdeteksi, genesis `deployments/genesis.json`) dan di akhir ada ringkasan untuk dikonfirmasi.

Tanpa terminal (CI, SSH tanpa tty), set lewat environment:
```bash
NODE_ID=device-b YES=1 PUBLIC_URL=http://<ip-b>:9000 ./scripts/join-validator.sh
```

- Tidak ada daftar peer yang diisi manual. Node menemukan validator lewat DNS seed di `deployments/dnsseed.env` (bagian 5), dan seed **harus memuat semua** validator genesis saat ini karena validator genesis tidak punya URL di chain.
- Variabel lain: `HTTP_PORT` (9000), `NODE_API_KEY` (`dev-node-key`), `DNSSEED_FILE` (`deployments/dnsseed.env`), `DNS_SEEDS`, `DNS_RESOLVER`, `DNS_SEED_PORTS`, `GENESIS_FILE`, `ORGANIZATION`, `DATA_DIR` (`data/validator-<id>`), `NO_APPLY=1` (hanya jadi observer), `YES=1` (lewati konfirmasi), `SYNC_TIMEOUT_SECS` (180).
- Pendaftaran langsung mempromosikan node Anda menjadi validator aktif tanpa perlu voting dari operator lain.
- Key disimpan di `DATA_DIR/identity.env` (izin 600). Cadangkan dan jangan dibagikan. `DATA_DIR/node.env` hanya catatan nilai terakhir dan bukan untuk di-source.

## Jalan pintas lintas-OS: Docker (Linux, macOS, Windows)

Skrip yang sama tersedia sebagai image Docker, jadi satu-satunya syarat adalah Docker (Docker Desktop di macOS dan Windows). Tidak perlu Go, bash, atau PowerShell.

**1. Build image sekali** (di folder repo, perintah sama di semua OS):
```bash
docker build -f deployments/Dockerfile --target validator -t join-validator .
```

**2. Jalankan pertama kali, interaktif** (skrip menanyakan ID node, port, `NODE_API_KEY`, alamat publik, organisasi, genesis; DNS seed otomatis memakai `/app/deployments/dnsseed.env`):
```bash
docker run -it --name validator -v validator-data:/data -p 9000:9000 join-validator
```
Di Linux tambahkan `--add-host=host.docker.internal:host-gateway` kalau DNS seed berada di mesin yang sama dengan Docker ini.

- **Alamat publik** harus alamat yang bisa dijangkau validator lain, yaitu IP LAN mesin ini dan port yang dipublikasikan, misalnya `http://192.168.1.20:9000`. Dari dalam container, IP container tidak berguna sehingga skrip sengaja tidak menebaknya. Cari IP: macOS `ipconfig getifaddr en0`, Linux `hostname -I`, Windows `ipconfig`.
- **DNS seed** otomatis membaca `deployments/dnsseed.env`. Jika perlu override di container (mis. di `dnsseed.env` masih `127.0.0.1`), timpa dengan `-e DNS_RESOLVER=<ip-lan-seed>:15353 -e DNS_SEED_PORTS=9001,9002,9003`.
- **Genesis** default adalah `deployments/genesis.json` yang ikut di image. Untuk genesis lain: `-v "$PWD/genesis.json:/genesis.json:ro" -e GENESIS_FILE=/genesis.json`.

Setelah pendaftaran ter-commit, node langsung aktif sebagai validator dan skrip menahan container di foreground sambil menampilkan log node.

**3. Jalankan seterusnya di latar belakang.** Konfigurasi dan identitas tersimpan di volume `validator-data`, jadi tidak ditanyakan lagi:
```bash
docker start validator
docker update --restart unless-stopped validator     # opsional: hidup lagi setelah reboot
```

**Operasi sehari-hari**
```bash
docker logs -f validator                                              # log node
docker exec validator /app/scripts/join-validator.sh status          # height, status anggota/pemohon, suara
docker stop validator                                                 # berhenti dengan rapi
```

**Tanpa terminal** (otomasi atau server tanpa tty), semua nilai lewat `-e`:
```bash
docker run -d --name validator -v validator-data:/data -p 9000:9000 --restart unless-stopped \
  -e NODE_ID=device-b -e YES=1 -e PUBLIC_URL=http://192.168.1.20:9000 \
  -e DNS_RESOLVER=192.168.137.88:15353 -e DNS_SEED_PORTS=9001,9002,9003 \
  join-validator
```
Di PowerShell, ganti `\` di akhir baris dengan backtick (`` ` ``) atau tulis dalam satu baris.

**Yang perlu diketahui**
- Gunakan **named volume** (`validator-data`) seperti di atas. Bind mount dari host Linux dimiliki root dan tidak bisa ditulis user `app` di dalam container.
- **Identitas (private key) ada di volume**, di `/data/identity.env`. Cadangkan: `docker run --rm -v validator-data:/data -v "$PWD":/backup alpine cp /data/identity.env /backup/`. Menghapus volume berarti kehilangan identitas, dan ID itu tidak bisa dipakai lagi dengan key baru (`GOV_ID_TAKEN`).
- **Firewall:** port yang dipublikasikan harus bisa dimasuki dari LAN. Di Windows, izinkan lewat Windows Defender Firewall (PowerShell sebagai Administrator: `New-NetFirewallRule -DisplayName validator-9000 -Direction Inbound -Protocol TCP -LocalPort 9000 -Action Allow`).
- **Ctrl+C** pada container interaktif menghentikan node dengan rapi, tetapi `docker stop` lebih baik (exit code 0).
- Mengganti port host (`-p 9100:9000`) berarti `PUBLIC_URL` harus memakai 9100. Port di dalam container tetap 9000.

Bagian berikut menjelaskan langkah yang sama secara manual.

## 3. Menyiapkan binary

```bash
git clone <url-repo> && cd blockchain
make build            # menghasilkan bin/node, bin/keygen, dll.
```

Atau lewat Docker:
```bash
docker build -f deployments/Dockerfile -t golang-blockchain:dev .
```

## 4. Jalur A: Observer

### 4.1 Tulis file env

Simpan sebagai `my-node.env` (jangan di-commit):

```bash
HTTP_ADDR=:9000
BLOCKS_DIR=./data/blocks                   # blok disimpan sebagai nc00000.dat dst.
GENESIS_FILE=deployments/genesis.json      # salinan genesis jaringan
CHAIN_ID=golang-blockchain-dev
NODE_API_KEY=dev-node-key                  # lihat bagian 7
NODE_ID=lembaga-y                          # unik; pola [A-Za-z0-9._-]{1,64}
DNS_RESOLVER=<ip-seed>:15353               # server dnsseed; kosong = DNS sistem (lihat bagian 5)
DNS_SEED_PORTS=9000                        # port HTTP node pada tiap IP dari seed
```

Pilih `NODE_ID` yang akan Anda pakai seterusnya. Kalau nanti mendaftar jadi validator, id ini tidak bisa diganti.

`NODE_PRIVATE_KEY` sengaja tidak diisi: tanpa key, node otomatis menjadi observer.

### 4.2 Jalankan

Node membaca environment proses, bukan file env, jadi muat dulu:

```bash
set -a; source my-node.env; set +a
./bin/node
```

Dengan Docker, file env bisa langsung dipakai:
```bash
docker run -d --name node-saya --env-file my-node.env \
  -e GENESIS_FILE=/app/deployments/genesis.json -e BLOCKS_DIR=/data/blocks \
  -v node-saya-blocks:/data/blocks -p 9000:9000 \
  golang-blockchain:dev /app/bin/node
```
(Untuk Docker, jangan memakai path lokal di `GENESIS_FILE` dan `BLOCKS_DIR` di dalam `my-node.env`, atau timpa dengan `-e` seperti di atas. Untuk memakai genesis Anda sendiri, mount dengan `-v $PWD/genesis.json:/app/deployments/genesis.json:ro`.)

### 4.3 Yang terjadi saat start

1. Node menanyakan DNS seed dan membuat daftar peer dari node yang menjawab probe (bagian 5).
2. Node mencoba sinkron awal: mengunduh blok per batch 100 dan memverifikasi tanda tangan kuorum tiap blok. Selama tahap ini port HTTP belum terbuka. Kalau peer tidak terjangkau, tahap ini bisa memakan beberapa detik sebelum server menyala.
3. HTTP terbuka, lalu loop sinkron berjalan terus dan node menanyakan DNS seed lagi tiap `DISCOVERY_INTERVAL_MS` untuk peer baru.

### 4.4 Verifikasi bahwa node benar-benar sinkron

`/readyz` bernilai 200 **tidak membuktikan node sudah sinkron**. Kalau tidak ada peer yang terjangkau, node tetap siap dengan chain kosong (hanya genesis, height 0). Bandingkan height dan hash dengan node lain:

```bash
K='X-Node-Key: dev-node-key'
curl -s -H "$K" localhost:9000/p2p/head                 # node Anda
curl -s -H "$K" http://<ip-peer>:9001/p2p/head          # node yang sudah ada
curl -s -H "$K" localhost:9000/internal/chain/verify    # {"valid":true,...}
curl -s -H "$K" localhost:9000/p2p/validators           # validator set yang dibaca dari chain
```

Node sinkron bila `height` dan `hash` sama dengan peer, `fork_detected` bernilai `false`, dan `verify` mengembalikan `valid: true`. Log juga menampilkan `sync: committed block from peer` untuk tiap blok yang diunduh.

Selesai. Anda sekarang observer yang aktif.

## 5. Menemukan peer

Satu-satunya cara node menemukan peer adalah **DNS seed**, seperti kontak pertama node Bitcoin. Tidak ada `PEERS`, `peers.json`, `genesis.seed_nodes`, atau gossip. Buku alamat hasil penemuan bisa dilihat lewat `GET /internal/peers` (butuh `X-Node-Key`).

### 5.1 DNS seed `dnsseed.ledra.web.id`

Domain `dnsseed.ledra.web.id` tertanam di node (`DNS_SEEDS`), jadi node otomatis menanyakannya. Alurnya:

1. Node meminta record A `dnsseed.ledra.web.id`; server `dnsseed/` menjawab hingga 10 IP node yang aktif.
2. Record A tidak memuat port dan id, jadi node mencoba tiap `IP:port` dari `DNS_SEED_PORTS` lewat `GET /p2p/head` (dengan `X-Node-Key` miliknya) dan membaca `node_id` dari jawabannya.
3. Node yang menjawab masuk ke buku alamat. Seed ditanya lagi tiap `DISCOVERY_INTERVAL_MS`, dan tiap 2 detik selama belum ada peer, jadi node yang start belakangan tetap ditemukan.
4. Bila seed mati atau belum mengembalikan IP, node tetap menyala sendirian dan mencoba lagi; tidak ada cadangan lain. Jalankan lebih dari satu seed (`DNS_SEEDS=a,b`) untuk ketahanan.

**Seed harus mengembalikan semua validator.** Validator genesis tidak punya URL di chain, jadi validator yang tidak muncul dari seed tidak dikenal node ini, dan node ini tidak bisa memberi atau menerima suara darinya. Validator yang bergabung lewat chain membawa URL on-chain, jadi tidak bergantung pada seed.

**Menjalankan seed** (di mesin yang bisa dijangkau semua node):
> `[TODO/INCOMPLETE]` Direktori/source code server `dnsseed/` tidak disertakan di dalam repository ini dan harus dijalankan sebagai service terpisah (atau gunakan `DNS_SEEDS=none` untuk node tunggal).

```bash
cd dnsseed
go run . -dnsPort 15353 -p2pPort 9000 -bootstrapIPs 192.168.1.10,192.168.1.11,192.168.1.12
```
- `-p2pPort` harus sama dengan port HTTP node. Bawaan `8333` salah untuk proyek ini.
- `-bootstrapIPs` harus IP LAN node, bukan `127.0.0.1`. Dengan `127.0.0.1`, mesin lain akan menghubungi dirinya sendiri.
- Crawler hanya memeriksa IP yang tercantum dan tidak belajar IP baru. Validator baru baru bisa ditemukan joiner berikutnya setelah operator seed menambahkan IP-nya dan seed dijalankan ulang.
- Satu IP dengan beberapa node (layout dev 9001 sampai 9003 di satu mesin) tidak bisa dibedakan lewat record A. Isi `DNS_SEED_PORTS=9001,9002,9003` di node yang bergabung, dan `-p2pPort` salah satunya.
- Port 5353 dipakai mDNSResponder di macOS (`bind: address already in use`). Pakai port lain seperti `15353`. Port standar `53` butuh hak akses root.

**Mengarahkan node ke seed lokal.** Pilih salah satu:
- `DNS_RESOLVER=<ip-seed>:15353`, cara paling andal. Node mengirim query langsung ke server itu dan tidak bergantung pada `/etc/resolver`, `hosts`, atau resolver sistem. Di dalam container, jangan pakai `127.0.0.1`; pakai `host.docker.internal:15353` atau IP LAN mesin seed.
- DNS sistem: teruskan domain itu ke seed, mis. dnsmasq `server=/dnsseed.ledra.web.id/192.168.1.5#15353`, atau di macOS file `/etc/resolver/dnsseed.ledra.web.id` berisi `nameserver 192.168.1.5` dan `port 15353`. Node versi `CGO_ENABLED=0` (image Docker) memakai resolver Go yang mengabaikan `/etc/resolver`, jadi untuk Docker tetap pakai `DNS_RESOLVER`.

**Bergabung tanpa mengetik IP peer:**
```bash
DNS_RESOLVER=192.168.1.5:15353 DNS_SEED_PORTS=9000 ./scripts/join-validator.sh up
```
Skrip menanyakan `DNS_RESOLVER` dan `DNS_SEED_PORTS`, lalu menunggu sampai ada peer yang menjawab, mencetak id yang ditemukan, lalu melanjutkan seperti biasa. Periksa daftar itu: bila ada validator yang tidak tercantum, tambahkan IP-nya ke `-bootstrapIPs` seed dan jalankan ulang seed.


## 6. Jalur B: Validator

Lakukan jalur A sampai node sinkron, lalu:

### 6.1 Buat identitas

```bash
go run ./cmd/keygen -node lembaga-y
```
Keluarannya:
```
NODE_ID=lembaga-y
NODE_PRIVATE_KEY=<seed base64 acak>
# public key (goes on-chain in the join request): <base64>
```
Simpan `NODE_PRIVATE_KEY` di tempat aman (secret manager atau file dengan izin terbatas). Siapa pun yang memegangnya bisa menandatangani blok atas nama lembaga Anda. Public key akan masuk ke chain, jadi tidak rahasia.

### 6.2 Jalankan ulang node dengan key

Tambahkan ke `my-node.env`:
```bash
NODE_ID=lembaga-y
NODE_PRIVATE_KEY=<dari keygen>
```
`NODE_ID` harus sama persis dengan yang dipakai `keygen`. Restart node, lalu pastikan masih sinkron (bagian 4.4). Node masih observer sampai transaksi join di bawah ter-commit.

### 6.3 Daftar & Langsung Aktif (tx on-chain)

```bash
K='X-Node-Key: dev-node-key'
curl -s -H "$K" -H 'Content-Type: application/json' \
  -X POST http://localhost:9000/internal/validators/apply \
  -d '{"url":"http://<alamat-publik>:9000","organization":"Lembaga Y"}'
```
Node menandatangani permintaan dengan `NODE_PRIVATE_KEY`, lalu menyiarkannya ke validator. Respons `202` dengan `tx_hash` berarti diterima. Begitu transaksi masuk blok, validator baru langsung masuk ke `validators` dan aktif pada **blok berikutnya** tanpa perlu voting `ADD`.

`url` harus alamat yang bisa dijangkau validator lain. Alamat ini tercatat permanen di chain.

### 6.4 Mengeluarkan Validator (Opsional — Voting Mayoritas `REMOVE`)

Untuk mengeluarkan validator yang bermasalah atau offline, operator validator aktif memberikan suara `REMOVE` di node masing-masing (ambang mayoritas `⌊N/2⌋+1`):

```bash
curl -s -H "X-Node-Key: <key-node-mereka>" -H 'Content-Type: application/json' \
  -X POST http://<node-mereka>/internal/validators/vote \
  -d '{"candidate_id":"lembaga-y","action":"REMOVE"}'
```

| Validator aktif (N) | Suara REMOVE yang dibutuhkan |
|---|---|
| 3 | 2 |
| 4 | 3 |
| 5 | 3 |

Satu validator hanya bisa memilih sekali per kandidat dan aksi (`GOV_DUPLICATE_VOTE`), dan non-validator tidak bisa memberi suara (`GOV_SIGNER_NOT_VALIDATOR`).

### 6.5 Verifikasi

Setelah transaksi join ter-commit di blok H, perubahan berlaku mulai **blok H+1**:

```bash
curl -s -H "$K" localhost:9000/p2p/validators | jq '.data | {quorum, validators: [.validators[].id], slot_leader}'
```
Id Anda muncul di `validators` dan `quorum` naik bila N berubah. Tidak perlu restart: node otomatis mulai memberi suara dan mengusulkan blok pada gilirannya. Di log akan muncul `committed block` dengan `proposer=lembaga-y`, dan blok yang dibuat node lain menyertakan tanda tangan Anda.

Alternatif baca-saja tanpa kunci node: `GET /api/v1/explorer/validators` pada API gateway.

## 7. Kunci akses (`NODE_API_KEY`) dan mode jaringan

Setiap panggilan antar-node mengirim header `X-Node-Key` berisi `NODE_API_KEY` **pemanggil**. Node penerima memeriksanya terhadap `NODE_API_KEY`-nya sendiri bila `P2P_PUBLIC=false` (default). Akibatnya:

| Mode | Syarat | Konsekuensi |
|---|---|---|
| Konsorsium (`P2P_PUBLIC=false`, default) | Semua node memakai `NODE_API_KEY` yang **sama** | Tertutup, tetapi kunci harus dibagikan ke semua lembaga |
| Publik (`P2P_PUBLIC=true` di node yang melayani) | Tidak ada | Siapa pun bisa membaca `/p2p/*` dan mengirim tx. **Nomor rekening kontraktor di payload blok terbuka tanpa masking**, dan siapa pun bisa mengirim pendaftaran validator (spam on-chain) |

Perlu diingat: kunci bersama berarti pemegang kunci bisa memanggil `/internal/*` di node Anda (API operator). Keputusan antara dua mode ini untuk lembaga nyata masih terbuka (lihat Open Questions di catatan proyek). Nilai `dev-node-key` hanya untuk pengembangan.

Konsensus tetap aman di kedua mode: proposal harus membawa tanda tangan proposer, dan blok harus membawa tanda tangan kuorum, jadi `NODE_API_KEY` bukan pengaman integritas data.

## 8. Skenario dua komputer di LAN

1. Di komputer utama, cari IP LAN (`ipconfig getifaddr en0` di macOS) dan jalankan stack. Pakai port host default 9001–9003, atau samakan dengan override Anda.
2. Jalankan seed yang menjangkau komputer utama (bagian 5.1), di komputer mana pun di LAN: `go run . -dnsPort 15353 -p2pPort 9001 -bootstrapIPs <ip-utama>` dari folder `dnsseed`. Ketiga node ada di satu IP dengan port 9001–9003, jadi di komputer kedua isi `DNS_RESOLVER=<ip-seed>:15353` dan `DNS_SEED_PORTS=9001,9002,9003`. Untuk stack compose di komputer utama, jalankan `dnsseed` di host dengan `-bootstrapIPs <ip-LAN-komputer-utama>` (bukan `127.0.0.1`) dan `-p2pPort 9001`; node di compose sudah diarahkan ke `host.docker.internal:15353` dan port 9001–9003 oleh `deployments/env/common.env`.
3. Jalankan node (bagian 4.2), lalu verifikasi (4.4).
4. Kalau gagal tersambung: cek firewall komputer utama, Wi-Fi dengan *client isolation* (umum di jaringan kantor atau kampus), dan jam kedua komputer.

## 9. Referensi variabel lingkungan node

| Env | Default | Keterangan |
|---|---|---|
| `NODE_ID` | wajib | Identitas node. Pola `[A-Za-z0-9._-]{1,64}` bila akan jadi validator |
| `CHAIN_ID` | wajib | Harus sama dengan `chain_id` genesis |
| `GENESIS_FILE` | wajib | Path `genesis.json` jaringan |
| `NODE_API_KEY` | wajib | Lihat bagian 7 |
| `BLOCKS_DIR` | kosong | Penyimpanan blok berupa file. Wajib bila tidak memakai `DATABASE_URL` |
| `DATABASE_URL` | kosong | Alternatif: blok di Postgres (bila `BLOCKS_DIR` kosong) |
| `NODE_PRIVATE_KEY` | kosong | Seed Ed25519 base64. Kosong = observer |
| `DNS_SEEDS` | `dnsseed.ledra.web.id` | Domain seed dipisah koma. `none` = matikan penemuan (node tunggal) |
| `DNS_RESOLVER` | kosong | `host:port` server DNS seed, mis. `127.0.0.1:15353`. Kosong = DNS sistem |
| `DNS_SEED_PORTS` | `9000` | Port HTTP node yang dicoba pada tiap IP hasil record A, dipisah koma |
| `P2P_PUBLIC` | `false` | `true` = `/p2p/*` tanpa `X-Node-Key` |
| `HTTP_ADDR` | `:9000` | Alamat listen |
| `SYNC_INTERVAL_MS` | `3000` | Jeda sinkron berkala |
| `DISCOVERY_INTERVAL_MS` | `30000` | Jeda menanyakan DNS seed lagi |
| `ROUND_TIMEOUT_MS` | `3000` | Lama giliran satu validator. Samakan dengan validator lain |
| `BLOCK_INTERVAL_MS` | `1000` | Frekuensi cek produksi blok |
| `LOCK_FILE` | `BLOCKS_DIR/consensus-lock.json` | Lock satu-suara-per-height. Jangan dihapus pada validator |
| `LOG_LEVEL` | `info` | |

## 10. Operasional setelah bergabung

- **Backup:** salin `BLOCKS_DIR` (khususnya `consensus-lock.json` pada validator) dan simpan `NODE_PRIVATE_KEY` terpisah. Menghapus `consensus-lock.json` pada validator membuka risiko memberi suara ganda untuk height yang sama setelah restart.
- **Melihat isi blok:** `python3 scripts/dump-blocks.py <BLOCKS_DIR>`.
- **Restart:** aman. Node memutar ulang chain dari disk, lalu mengejar blok yang terlewat.
- **Keluar sebagai validator:** validator lain memberi suara `REMOVE` untuk id Anda. Mematikan node saja tidak mengeluarkan Anda dari set, dan kuorum tetap dihitung dari semua anggota.
- **Mengganti alamat publik:** belum ada transaksi untuk mengubah `url` validator. Satu-satunya jalan adalah di-`REMOVE` lalu mendaftar ulang.
- **Jangan menambah validator yang sering offline.** Kuorum naik seiring jumlah validator. Dengan 4 validator (kuorum 3), dua node mati sudah menghentikan chain.

## 11. Pemecahan masalah

| Gejala | Penyebab dan solusi |
|---|---|
| Server lama sekali menyala | Sinkron awal mencoba tiap peer lebih dulu. Peer tak terjangkau berarti menunggu timeout beberapa detik. Periksa seed dan `GET /internal/peers` |
| `/readyz` 200 tetapi height 0 | Seed tidak memberi peer. Periksa `dnsseed` berjalan, `-bootstrapIPs`, `-p2pPort`, `DNS_RESOLVER`, `DNS_SEED_PORTS`, lalu `GET /internal/peers` |
| `401 ERR_UNAUTHORIZED` pada `/p2p/*` | Header `X-Node-Key` tidak cocok dengan `NODE_API_KEY` node penerima (bagian 7) |
| Gagal start: `NODE_ID ... is a validator but NODE_PRIVATE_KEY is missing or does not match` | Node sudah menjadi anggota validator set tetapi key kosong atau salah |
| `CHAIN_ID ... does not match genesis chain_id` | `CHAIN_ID` dan `genesis.json` tidak sepasang |
| Blok peer ditolak, height tidak naik | Genesis berbeda dengan jaringan, atau jam komputer bergeser jauh |
| Log `fork detected; halting sync from peer` | Peer itu punya chain berbeda. Node berhenti mengambil blok dari peer tersebut |
| Receipt `GOV_ID_TAKEN` | `NODE_ID` sudah dipakai key lain di chain. Pilih id baru |
| Receipt `GOV_ALREADY_APPLIED` atau `GOV_ALREADY_MEMBER` | Pendaftaran sudah ada atau Anda sudah anggota |
| Pendaftaran tidak kunjung disetujui | Suara `ADD` belum mencapai ambang (bagian 6.4). Cek `votes` di `/p2p/validators` |
| `ERR_CONSENSUS_LOCKED` di log validator | Validator itu sudah memberi suara untuk blok lain pada height yang sama. Normal setelah ronde gagal, leader berikutnya mengajukan ulang blok yang terkunci |
| Chain berhenti setelah beberapa validator mati | Kurang dari kuorum yang online. Hidupkan kembali node atau `REMOVE` validator yang hilang selama masih ada kuorum |

## 12. Batasan yang perlu diketahui

- Konsensus ini **tahan crash (CFT), bukan tahan Byzantine (BFT)**. Validator yang sengaja berbuat curang bisa memicu fork. Itulah alasan validator wajib disetujui mayoritas.
- Suara terpecah ke tiga blok berbeda selama beberapa ronde berturut-turut bisa membuat chain macet di satu height (kasus langka). Penyelesaian penuh butuh protokol seperti Tendermint.
- Node baru mengunduh dan memutar ulang seluruh chain. Belum ada snapshot atau mode pruned.
- Versi node harus seragam. Node versi lama tidak kompatibel dengan RPC `/p2p/*` dan leader bergiliran.
