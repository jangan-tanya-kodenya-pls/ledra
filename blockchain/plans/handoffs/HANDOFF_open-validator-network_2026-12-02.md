# Blockchain anggaran pemerintah: jaringan node ala Bitcoin (peer discovery + observer) dan validator terbuka dengan persetujuan + leader bergiliran

**Date:** 2026-12-02
**Status:** IN PROGRESS (fitur selesai dan teruji di Docker; belum di-commit, UI/explorer belum diadaptasi)
**Bead(s):** none (bd tidak tersedia di mesin ini)
**Epic:** none
**Chain:** `standalone-30afcd95` seq `1`
**Parent:** `none — first in chain`
**Prior chain:** none — first in chain

---

## Reference Documents

- `plan.md` (di `blockchain/`) — spesifikasi MVP asli (Section 6–19 mengikat; Section 18 = Decision Log; Section 13 = invariant). Belum diperbarui untuk perubahan sesi ini.
- `README.md`, `docs/architecture.md` (section baru "Jaringan Node Multi-Lembaga & Peer Discovery"), `docs/security.md`, `docs/api.md` — dokumentasi proyek, sudah saya perbarui.
- `~/.claude/CLAUDE.md` — hanya berisi aturan `/graphify`. Tidak ada CLAUDE.md proyek.
- `../web/` (Next.js, untracked, milik user, `AGENTS.md` ada di sana) — tidak saya sentuh sama sekali.

## The Goal

Prototype permissioned blockchain Go (modul `golang-blockchain`, Go 1.27.1) untuk pencatatan dan pencairan anggaran pemerintah awalnya hanya punya 3 validator statis (node1–3 di genesis, leader tetap node1, API key bersama). User ingin jaringan ini bisa dikelola banyak lembaga dan bisa diikuti orang luar "seperti Bitcoin", tetapi disesuaikan kebutuhan proyek: transfer bank tidak bisa dibatalkan, jadi blok harus final.

Dua permintaan berurutan: (1) node baru menemukan jaringan seperti Bitcoin (peers.dat → DNS seed berisi node validator → seed node hardcoded) dan siapa pun bisa menjalankan node (observer full node); (2) orang luar bisa menjadi **validator**, bukan hanya observer. Untuk (2) user memilih lewat AskUserQuestion: **pendaftaran on-chain + persetujuan mayoritas validator** dan **leader bergiliran**.

End state: lembaga lain menjalankan node, mendaftar lewat transaksi on-chain, disetujui mayoritas, lalu ikut membuat dan menandatangani blok tanpa mengetahui API key lembaga lain, dan chain tidak berhenti kalau satu node mati.

## Where We Are

- Semua `go test -race ./...` lulus (app, blockchain, config, http, nodeclient, p2p, payment, mockbank, smartcontract, filestore, memstore); `go vet ./...` dan `gofmt -l` bersih. Terakhir dijalankan sebelum handoff ini; semua terkonfirmasi (hasil cached pada run terakhir).
- **Tidak ada commit.** Git root = `/Users/alfaridzi/dev/lomba/blockchain` (subfolder `blockchain/`), branch `web`, satu-satunya commit `de93b49 first commit`. 21 file modified (+1083/−264), 6 path baru (lihat Files Changed). `../web/` untracked sejak awal (bukan dari saya).
- **Peer discovery** (`internal/p2p/discovery.go`, 164 baris): `Bootstrap(ctx, Sources)` = peers file → DNS seeds (TXT `id=url`, timeout 60s `DNSSeedTimeout`) → `genesis.seed_nodes`; `QueryDNSSeeds`, `ParseEntry`, `NormalizeURL` (hanya http/https absolut), `LoadPeersFile`, `SavePeersFile` (tulis temp + rename atomik).
- **Observer node**: `NODE_PRIVATE_KEY` opsional. Tanpa key atau bukan anggota validator set = observer (verifikasi, relay, tidak vote). `RunNode` mengecek: jika `NODE_ID` anggota validator set tetapi key kosong/tidak cocok → error startup.
- **Peer exchange**: `runPeerExchange` (di `internal/app/node.go`) tiap `DISCOVERY_INTERVAL_MS` (default 30 dtk; 0 → default) memanggil `GET /p2p/peers?advertise=<id>=<PUBLIC_URL>` ke semua peer, menambah peer baru lewat `Consensus.AddPeer(id,url,false)`, menyimpan ke `PEERS_FILE`.
- **Validator set on-chain** (`internal/blockchain/validatorset.go`, 407 baris): tx `VALIDATOR_JOIN_REQUESTED` (self-signed) dan `VALIDATOR_VOTE` (ADD/REJECT/REMOVE oleh validator aktif); ambang = `floor(N/2)+1` dari anggota saat ini; perubahan di blok H berlaku untuk blok H+1.
- **Leader bergiliran** (`internal/blockchain/consensus.go`, 656 baris): `SlotLeader()` = `members[(head.Height+1+round) % N]`, `round = (now − head.TimestampMs)/ROUND_TIMEOUT_MS` (default 3000).
- **Lock satu-vote-per-height**: `tryLock` menyimpan blok yang di-vote ke `LOCK_FILE` (default `BLOCKS_DIR/consensus-lock.json`) sebelum vote dikirim; `LockedBlock(height)`; `adoptPeerLock` (leader baru menarik lock lewat `GET /p2p/consensus/lock?height=` dan mengajukan ulang blok yang di-lock).
- **RPC konsensus dipindah** dari `/internal/consensus/*` ke `/p2p/consensus/{propose,commit,lock}` plus `/p2p/tx` (relay), `/p2p/validators`, `/p2p/head`, `/p2p/blocks`, `/p2p/peers`. Proposal wajib membawa vote proposer di `Signatures` (`checkProposerSignature`); hash blok tidak mencakup signatures.
- **Endpoint operator** (di `/internal`, pakai `X-Node-Key` node itu sendiri): `POST /internal/validators/apply {url, organization}` (node menandatangani JOIN dengan `NODE_PRIVATE_KEY`) dan `POST /internal/validators/vote {candidate_id, action}`.
- **Tx relay**: `Consensus.SubmitTx` = `ReceiveTx` (validasi + mempool) lalu `fanOut` `RelayTx` ke semua validator peer; `ReceiveTx` tidak me-relay ulang (tidak ada loop). Semua validator punya mempool berisi tx sehingga siapa pun yang dapat giliran bisa memasukkannya.
- **Config**: `LEADER_ID` dihapus (env lama diabaikan). Baru: `DNS_SEEDS`, `PEERS_FILE`, `PUBLIC_URL`, `P2P_PUBLIC` (default false), `DISCOVERY_INTERVAL_MS`, `ROUND_TIMEOUT_MS`, `LOCK_FILE`.
- **Tooling**: `go run ./cmd/keygen -node <id>` mencetak `NODE_ID`, `NODE_PRIVATE_KEY` acak, dan public key. `cmd/keygen` juga menulis `seed_nodes` di genesis dan `PUBLIC_URL` di env node (hasil `-deterministic -out <tmp>` identik dengan `deployments/genesis.json`, diverifikasi dengan diff JSON).
- **Compose**: service baru `observer1` (profile `observer`) dan `lembaga-x` (profile `outsider`); volume `observer1blocks`, `lembagaxblocks`.
- **Stack Docker masih berjalan** (project compose `blockchain`, up ±22 jam saat handoff): node1–3, postgres, api, worker, mockbank, observer1, lembaga-x (lihat tabel port di Evidence).
- Dokumen diperbarui: README (bullet fitur, diagram, Known Limitations "Ketersediaan"), `docs/architecture.md` (diagram sequence + section jaringan/validator/leader), `docs/security.md` (CFT, bukan BFT).
- **Belum dikerjakan**: explorer API (`GET /api/v1/explorer/nodes` hanya membaca `NODE_URLS` = node1–3) dan UI `../web` belum menampilkan validator baru; skenario 2 komputer di LAN belum diuji; `docs/api.md` baris 183 masih menyebut `ERR_LEADER_UNAVAILABLE`.

## What We Tried (Chronological)

1. **Eksplorasi arsitektur (awal).** Membaca `config.go`, `node.go`, `sync.go`, `consensus.go`, `genesis.go`, `chain.go`, `validator.go`, `transaction.go`, `nodeclient/client.go`. Temuan: PoA statis, `PEERS` = peta `nodeID=URL`, semua `/internal/*` dilindungi satu `NODE_API_KEY` (`NodeKeyMiddleware`), replay/sync memvalidasi tanda tangan kuorum (`ValidateReplay`) sehingga observer bisa memverifikasi sendiri. Hash genesis hanya bergantung `chain_id` + `genesis_time_ms`, jadi menambah field `seed_nodes` aman.
2. **Peer set dinamis.** `Consensus.peers` statis diganti map dengan `peersMu`; `Peers()` snapshot; `AddPeer(id,url,trusted)`: gossip (tidak tepercaya) tidak boleh memakai id validator, tidak boleh menimpa id yang ada, maks `MaxGossipPeers = 8` (meniru 8 outbound Bitcoin). `sortedPeerIDs(peers)` kini menerima map.
3. **`markFork` hanya menyalakan `forkDetected` global bila peer adalah validator**; peer publik yang berbohong cukup masuk `forkedPeers` (diblokir dari sync). Alasan: kalau tidak, satu peer jahat bisa membuat validator menampilkan fork.
4. **Konfigurasi discovery.** Percobaan pertama menambah validasi `DISCOVERY_INTERVAL_MS > 0` → `TestNodeConfigRequiresBlockStorage` gagal karena test membangun `NodeConfig` literal dengan nilai 0. Perbaikan: hapus validasi, `runPeerExchange` memakai default 30 dtk bila ≤ 0 (pola sama dengan `NewConsensus`).
5. **Uji Docker pertama (observer).** Port 5432 dan 8090 ternyata dipakai stack lain (project compose `golang-blockchain` milik user, serta container lain). Solusi: env override `POSTGRES_PORT`, `NODE1_PORT`..., `MOCKBANK_PORT`, `API_PORT`. Observer bootstrap dari `genesis.seed_nodes` (log `p2p: bootstrapped from genesis seed nodes peers=3`), sinkron 20 blok.
6. **Celah ditemukan: observer tidak bisa saling menemukan** karena tidak pernah mengumumkan dirinya. Perbaikan: query `?advertise=id=url` pada `GET /p2p/peers`; handler memanggil `AddPeer(..., false)`. Terverifikasi: `/p2p/peers` node1 memuat `observer1` setelah observer jalan. Client `GetPeers(ctx, url, advertise)` memakai query param agar `doJSON` tidak diubah.
7. **Jawaban pertanyaan user soal tes 2 komputer di LAN** (mode ask, tanpa ubah kode): IP Mac `10.0.106.147`; alamat `http://node1:9000` di genesis/env tidak resolve dari PC lain sehingga PC2 wajib memakai `PEERS` berisi IP LAN (menang atas gossip). Skenario A observer di PC2 (`go run ./cmd/node` dengan env file), skenario B pindahkan node3 ke PC2 (ubah `PEERS` node1/node2, salin `NODE_PRIVATE_KEY`). Peringatan: firewall, client isolation Wi-Fi kantor/kampus, selisih jam (timestamp proposal divalidasi). **Tidak saya uji.**
8. **Pertanyaan desain validator terbuka.** Opsi yang saya ajukan ke user: (a) daftar + disetujui (direkomendasikan), (b) otomatis tanpa persetujuan, (c) PoW penuh; leader: (a) bergiliran, (b) tetap node1. User memilih (a) dan (a).
9. **Percobaan desain lock yang DITOLAK**: aturan "adopsi blok dengan lock round tertinggi" (ala Tendermint tanpa polka) tidak aman. Skenario: blok A sudah final (mayoritas lock A di round 0); blok B diajukan di round lebih tinggi dan hanya mendapat suara minoritas non-A; leader berikutnya mendengar lock B@round lebih tinggi, mengadopsi B, validator A membuka lock → B juga final → fork. Diganti aturan sederhana: validator **hanya pernah vote satu hash per height**; leader baru mengadopsi lock yang paling banyak dipegang (tie → hash terkecil) dan wajib mengajukan ulang blok itu.
10. **Pemeriksaan slot di sisi follower DITOLAK.** Ide awal: follower hanya vote jika proposer = pemegang slot (±1 round). Masalah: saat chain idle `round` sangat besar sehingga semua validator memenuhi syarat (tidak ada gunanya), dan test memanggil `ProduceBlockOnce` langsung. Keputusan: slot hanya mengatur *siapa yang mencoba* (`Run` loop memeriksa `IsLeader()`); keselamatan murni dari lock.
11. **Otentikasi RPC konsensus.** Menyadari validator luar tidak punya `NODE_API_KEY` lembaga lain, jadi `propose/commit` di `/internal` tidak akan pernah diterima. Dipindah ke `/p2p/*` (key hanya diminta bila `P2P_PUBLIC=false`) dan proposal diwajibkan membawa vote proposer yang diverifikasi (`ValidateVote`) supaya tidak ada yang bisa mengajukan blok atas nama validator.
12. **Eksekusi governance.** Opsi "tambah ke smartcontract engine" ditolak karena paket `smartcontract` mengimpor `blockchain` (kuorum adalah urusan konsensus). Dipilih `governanceExecutor` di paket `blockchain` yang membungkus executor asli: tx governance → `validatorState.apply` pada klon, sisanya → executor dalam (dipanggil **selalu**, bahkan dengan 0 tx, karena `Engine.Execute` menaikkan `BlockHeight` per panggilan), receipt digabung sesuai urutan tx, `commit` menjalankan keduanya.
13. **Validasi tx governance harus monoton.** `validateTxBase` dipakai juga saat memvalidasi blok; jika bergantung state yang bisa berubah, leader bisa menyusun blok dari mempool yang lalu ditolak seluruhnya. Solusi: JOIN divalidasi hanya dengan aturan immutable (signer == `validator_id`, pola id, public key valid, URL http(s), id bukan genesis signer) dan ditandatangani key di payload; VOTE memakai registri `keys` append-only (`knownKey`); semua konflik semantik (sudah anggota, id dipakai key lain, dsb.) menghasilkan **receipt REJECTED** dengan kode `GOV_*`, bukan blok invalid.
14. **Fix test lama.** `NewChain(genesis, "node1", ...)` → `NewChain(genesis, ...)` (sed ke `chain_test.go`, `consensus_test.go`, `node_cluster_test.go`); `NewValidator(g, "node1")` → `NewValidator(g, NewValidatorSet(g))`; `TestBlockValidationEdgeCasesAndPaymentIndexing` memakai asersi "proposer node2 ditolak" yang kini tidak benar → diubah: node2 sah, `"outsider"` ditolak; `TestLeaderDownReturnsLeaderUnavailable` → `TestLeaderDownAnotherValidatorProduces`.
15. **Kecelakaan `docker compose down -v`.** Saat menyiapkan uji outsider saya menjalankan `down -v` pada project `blockchain`; volume `blockchain_*` (blok node, pgdata, uploads) terhapus lalu dibuat ulang. Isinya data demo. Stack `golang-blockchain` (port 8080, 9001–9003) tidak tersentuh.
16. **Uji Docker kedua (outsider).** `docker compose --profile outsider --profile observer up -d`; `lembaga-x` apply → node1 vote ADD → node2 vote ADD → validator ke-4, `quorum` naik 2→3. Demo pencairan anggaran berhasil, node1 dimatikan dan chain tetap jalan (lihat Evidence).
17. **`scripts/demo.sh` saat node1 mati gagal** di langkah 0 ("Waiting for all 3 validator nodes to report online…" → timeout). Itu gerbang skrip, bukan kegagalan chain. Diuji ulang dengan memanggil API langsung (login admin, `POST /api/v1/projects?wait=true` ×5).

## Key Decisions

- **Validator terbuka tapi bergerbang persetujuan** (bukan otomatis, bukan PoW). Alasan: penyerang dengan banyak node akan menguasai mayoritas (Sybil) lalu mengotorisasi pencairan palsu; PoW bisa reorg sedangkan transfer bank tidak bisa dibatalkan.
- **Leader bergiliran, bukan fixed node1.** Menghilangkan single point of failure (terbukti: node1 mati, blok tetap final dalam ≤3 dtk).
- **Safety dari lock satu-vote-per-height; slot hanya untuk liveness.** Dua mayoritas pasti beririsan. Ditolak: adopsi lock round tertinggi (unsafe), cek slot di follower (hampa).
- **Lock dipersist sebelum vote keluar** (`os.WriteFile` tmp + `Rename`); jika gagal tulis, vote ditolak (lebih baik tidak vote daripada vote ganda setelah crash). Mode Postgres tanpa `BLOCKS_DIR` hanya persist bila `LOCK_FILE` di-set.
- **RPC konsensus di `/p2p/*`, diautentikasi tanda tangan**, bukan API key bersama. Konsekuensi: validator dari lembaga lain tidak butuh key lembaga lain; `/p2p` terlindungi `X-Node-Key` hanya jika `P2P_PUBLIC=false`.
- **`P2P_PUBLIC` default `false`.** Payload blok berisi nomor rekening kontraktor tanpa masking (`internal/smartcontract/rules.go`); mode publik membukanya. Validator luar tetap melihat data itu karena harus mengeksekusi ulang tx (inheren).
- **Gossip tidak tepercaya**: tidak bisa membajak id validator, maks 8 peer, hanya http(s). Sumber tepercaya (`PEERS`, peers file, DNS seed, genesis seed) boleh mengatur apa saja; `PEERS` selalu menang (setara `-addnode`).
- **Urutan bootstrap persis artikel Bitcoin**: peers file → DNS → seed node; DNS memakai TXT `id=url` (A record tidak cukup karena node = endpoint HTTP + id).
- **Validator on-chain dapat URL dari JOIN payload** (`validatorPeers()`: address book menang, lalu URL on-chain); `sync` juga memakai validator dari chain.
- **`IsValidator()` dinamis** (`privKey != nil && set.IsMember(nodeID)`), `Run` mengecek `IsLeader()` tiap tick, jadi node yang disetujui saat berjalan mulai membuat blok tanpa restart.
- **`PeerClient` interface**: `ForwardTx` diganti `RelayTx`, ditambah `GetLock`. `nodeclient.ForwardTx` (ke `/internal/tx`) dipertahankan karena test dan API memakainya sebagai "submit ke node tertentu".
- **Tidak ada transaksi "pembuka" genesis baru**: validator awal tetap dari `genesis.validators`; `Genesis.Quorum()` masih ada (dipakai test `assert.Equal(2, g.Quorum())`) tetapi konsensus memakai `ValidatorSet.Quorum()`.

## Evidence & Data

### Hasil uji Docker, validator ke-4 (heights, hash)

| Node | height | head hash | fork_detected |
|---|---|---|---|
| node1 | 43 | d09c7b2abb14 | false |
| node2 | 43 | d09c7b2abb14 | false |
| node3 | 43 | d09c7b2abb14 | false |
| lembaga-x | 43 | d09c7b2abb14 | false |
| observer1 | 43 | d09c7b2abb14 | false |

`GET /internal/chain/verify` pada node1, lembaga-x, observer1 → `{"valid":true,"height":43,"first_invalid_height":null}`.

### Proposer per blok (blok 1–43) dan tanda tangan per blok (blok ≥ 4)

| Proposer | jumlah blok |
|---|---|
| node1 | 26 |
| node3 | 7 |
| node2 | 5 |
| lembaga-x | 5 |

Tanda tangan per blok sejak join: 20 blok dengan `lembaga-x,node1,node2,node3` (4 vote) dan 20 blok dengan `node1,node2,node3` (3 vote). Catatan: node1 banyak karena banyak blok sebelum `lembaga-x` disetujui.

### Alur pendaftaran (suara berurutan)

| Langkah | Hasil di `GET /p2p/validators` |
|---|---|
| awal | `quorum 2`, validators `node1,node2,node3`, slot_leader `node3` |
| `lembaga-x` apply | applications `[lembaga-x, "Lembaga X (demo)"]` |
| node1 vote ADD | `votes {"ADD:lembaga-x":["node1"]}`, masih belum member |
| node2 vote ADD | validators `lembaga-x,node1,node2,node3`, `quorum 3`, applications `[]` |

### Uji node1 mati (5 proyek lewat API `?wait=true`)

| tx | status | blok | latensi |
|---|---|---|---|
| DOWN-1 | ACCEPTED | 44 | 1 s |
| DOWN-2 | ACCEPTED | 45 | 3 s |
| DOWN-3 | ACCEPTED | 46 | 1 s |
| DOWN-4 | ACCEPTED | 47 | 1 s |
| DOWN-5 | ACCEPTED | 48 | 0 s |

Head node2, node3, lembaga-x = 48 / `c3ac6531e1d9`. Proposer blok 44–48: lembaga-x 2, node2 2, node3 1. Setelah node1 dinyalakan: height 48 / `c3ac6531e1d9`, `fork_detected:false`.

### Uji observer awal (sebelum fitur validator)

Observer `observer1` (tanpa `PEERS`, tanpa key) sinkron 20 blok; log `committed block from peer` = 20; `verify` valid; `peers.json` berisi node1–3; setelah restart log `p2p: bootstrapped from peers file peers=3`. `/p2p/head` tanpa key → `ERR_UNAUTHORIZED` (default konsorsium).

### Port stack yang sedang berjalan (project compose `blockchain`)

| Service | Host port | Env override |
|---|---|---|
| postgres | 15433 | `POSTGRES_PORT=15433` |
| node1 / node2 / node3 | 19001 / 19002 / 19003 | `NODE1_PORT`, `NODE2_PORT`, `NODE3_PORT` |
| observer1 | 19010 | `OBSERVER1_PORT` |
| lembaga-x | 19020 | `LEMBAGA_X_PORT` |
| api | 18080 | `API_PORT` |
| mockbank | 18090 | `MOCKBANK_PORT` |

Container lain di mesin user (jangan disentuh): `golang-blockchain-*` (8080, 9001–9003, 5432, 8090), `l2-postgres` (5433), `ksatria-utbk-*`.

### Suite test (baru atau diubah)

| Test | File | Memverifikasi |
|---|---|---|
| `TestValidatorGovernanceJoinApproveRemoveAndReplay` | `internal/blockchain/validatorset_test.go` | join self-signed, 1 suara belum cukup, pemohon tak bisa vote sendiri (`GOV_SIGNER_NOT_VALIDATOR`), vote dobel (`GOV_DUPLICATE_VOTE`), kuorum 2→3, blok dengan 2 vote ditolak setelah N=4, REMOVE 3 suara, `GOV_ID_TAKEN`, replay `Init` + `VerifyFromStore` menghasilkan set identik |
| `TestJoinRequestStatelessRules` | idem | signer≠id, URL ftp, id `x=y`, id = genesis signer `api-gateway`, key payload ≠ key penandatangan |
| `TestValidatorVotesOnlyOncePerHeightAndLockSurvivesRestart` | `internal/blockchain/consensus_test.go` | proposal tanpa tanda tangan proposer ditolak, vote blok B setelah A → `ERR_CONSENSUS_LOCKED`, vote ulang A ok, lock bertahan setelah `NewConsensus` ulang dengan `LockFile` sama |
| `TestAddPeerTrustRulesAndObserver` | idem | gossip tak bisa membajak `node1`, cap 8, observer `HandlePropose` error, tidak menambah diri sendiri |
| `TestConsensusProposeCommitSyncAndForkDetection` (diubah) | idem | tepat 1 `IsLeader()`; Run loop memakai ketiga node: pemegang slot harus mengajukan ulang blok yang di-lock node1 (hash height 3 = `locked.Hash`) |
| `TestOutsiderAppliesGetsApprovedAndProposes` | `internal/app/node_cluster_test.go` | `lembaga-x` apply via HTTP in-process → node1 ProduceBlockOnce → node1 & node2 vote → node3 ProduceBlockOnce → outsider `SyncOnce` → `IsValidator()` → outsider ProduceBlockOnce, head height 3, proposer `lembaga-x`, ≥3 tanda tangan |
| `TestLeaderDownAnotherValidatorProduces` | idem | node1 offline, `SubmitTx` tetap sukses, node2 mem-produce dengan node3 |
| `TestBootstrapPriorityOrder`, `TestParseEntryRejectsNonHTTP` | `internal/p2p/discovery_test.go` | urutan file→DNS→seed, record rusak diabaikan, DNS tidak di-query bila file ada |

### Statistik perubahan

`git diff --stat`: 21 file, +1083/−264. Baris file kunci: `consensus.go` 656, `node.go` 653, `validatorset.go` 407, `validatorset_test.go` 150, `p2p/discovery.go` 164, `p2p/discovery_test.go` 64.

### Kode penolakan governance (receipt REJECTED) dan event (ACCEPTED)

Codes: `GOV_INVALID_PAYLOAD`, `GOV_ALREADY_MEMBER`, `GOV_ALREADY_APPLIED`, `GOV_ID_TAKEN`, `GOV_SIGNER_NOT_VALIDATOR`, `GOV_NO_APPLICATION`, `GOV_NOT_MEMBER`, `GOV_LAST_VALIDATOR`, `GOV_DUPLICATE_VOTE`. Events: `VALIDATOR_APPLIED`, `VALIDATOR_ADDED`, `VALIDATOR_REMOVED`, `VALIDATOR_APPLICATION_REJECTED`. Lock error: `ERR_CONSENSUS_LOCKED` (`blockchain.ErrCodeLocked`).

### Identitas dev `lembaga-x` (DEV ONLY, sudah ada di `deployments/env/lembaga-x.env`)

```
NODE_ID=lembaga-x
NODE_PRIVATE_KEY=nXZC6Ekcm/vlJ5UXJPA4p2qLlf6SQGvgsk7WktzGJTU=
public key: JhhtV2gnqJ1DzHAWkrz8asOIyXzbu9lIvD/XqD+8tWY=
PUBLIC_URL=http://lembaga-x:9000
```

### Pemetaan konsep Bitcoin (artikel Bitstack yang user tempel) → implementasi di sini

| Bitcoin Core | Fakta dari artikel | Di proyek ini |
|---|---|---|
| `peers.dat` | alamat peer yang pernah dihubungi; kosong untuk node baru; bisa ditambah manual | `PEERS_FILE` (`peers.json`), dibaca pertama; `PEERS` env = `-addnode` |
| DNS seeds | 10 server, record A, dikelola developer tepercaya, diminta daftar IP acak | `DNS_SEEDS` domain lembaga, record **TXT** `id=url`; timeout 60 dtk (`DNSSeedTimeout`) |
| Seed nodes hardcoded | >1000 IP di source, dipakai bila DNS tak menjawab 60 dtk | `genesis.seed_nodes` (`id→url`), ikut rilis; fallback terakhir |
| 8 koneksi outbound | lebih tepercaya (dipilih sendiri) | `MaxGossipPeers = 8` untuk peer hasil gossip |
| 125 inbound | tidak sepenuhnya tepercaya | tidak ada batas inbound (belum dikerjakan) |
| `getaddr`/`addr` | tukar alamat peer, node mengumumkan dirinya | `GET /p2p/peers?advertise=id=url` |
| Mining permissionless | siapa pun menambang | **tidak** ditiru: validator butuh persetujuan mayoritas (alasan irreversibilitas transfer bank) |
| Light/SPV, pruned, full | tiga jenis node | hanya validator dan observer full node; tidak ada SPV/pruned |

### Variabel lingkungan node (setelah perubahan)

| Env | Default | Catatan |
|---|---|---|
| `NODE_ID` | wajib | id di validator set (atau bebas untuk observer) |
| `NODE_PRIVATE_KEY` | kosong | seed Ed25519 base64; kosong = observer; wajib cocok dengan key on-chain bila anggota |
| `PEERS` | kosong | `id=url,...`; selalu menang atas sumber lain |
| `DNS_SEEDS` | kosong | koma-terpisah, TXT `id=url` (boleh beberapa entri per record, dipisah spasi) |
| `PEERS_FILE` | `BLOCKS_DIR/peers.json` | hanya jika `BLOCKS_DIR` di-set |
| `PUBLIC_URL` | kosong | alamat yang diumumkan ke peer dan dipakai di join request manual |
| `P2P_PUBLIC` | `false` | `true` = `/p2p/*` tanpa `X-Node-Key` |
| `DISCOVERY_INTERVAL_MS` | `30000` | 0 → 30 dtk |
| `ROUND_TIMEOUT_MS` | `3000` | lama slot per validator; `BLOCK_INTERVAL_MS` default 1000 = frekuensi tick produksi |
| `LOCK_FILE` | `BLOCKS_DIR/consensus-lock.json` | kosong di mode Postgres tanpa `BLOCKS_DIR` |
| `NODE_API_KEY` | wajib | dipakai untuk `/internal/*` (API gateway, worker, operator) dan `/p2p/*` bila tidak publik |

### Tabel endpoint node

| Route | Auth | Fungsi |
|---|---|---|
| `GET /p2p/head`, `/p2p/blocks`, `/p2p/peers`, `/p2p/validators` | `X-Node-Key` kecuali `P2P_PUBLIC` | replikasi + discovery + validator set |
| `POST /p2p/tx` | idem | relay tx bertanda tangan (`ReceiveTx`, tanpa relay ulang) |
| `POST /p2p/consensus/propose`, `/commit`; `GET /p2p/consensus/lock?height=` | idem + tanda tangan proposer/kuorum | konsensus |
| `POST /internal/tx`, `GET /internal/state/*`, `/internal/chain/verify`, `/internal/blocks*` | `X-Node-Key` | dipakai API/worker/explorer (tidak berubah) |
| `POST /internal/validators/apply`, `/vote` | `X-Node-Key` node itu sendiri | operator mengajukan atau memberi suara |
| `GET /readyz`, `/healthz` | publik | health |

### Fakta dev yang berguna saat menguji

- Genesis dev: `chain_id golang-blockchain-dev`, `genesis_time_ms 1795540620000` (2026-11-24T17:17:00Z), hash genesis `d84391cdad64a1ac2cdc866d1e77630223e5062704dd35a0c71cea9cf559fc1d`. Signer non-validator di genesis: `api-gateway` (7 tipe tx proyek/laporan) dan `payment-orchestrator` (`PAYMENT_STATUS_RECORDED`).
- `NODE_API_KEY=dev-node-key` (`deployments/env/common.env`). Akun API demo `admin/admin123` (ADMIN), `auditor/auditor123` (AUDITOR).
- Mock bank: 3 digit terakhir rekening menentukan perilaku (`...111` FAILED, `...222` PENDING→PAID, `...333` timeout→UNKNOWN→PAID, `...444` dua 503 lalu PAID). Contoh uji pakai rekening `1234567000` (langsung PAID).
- `make keygen` menjalankan `go run ./cmd/keygen -deterministic -out deployments`. Env node di `deployments/env/node*.env` memakai `BLOCKS_DIR` (flat file `nc*.dat`), sedangkan template `nodeEnv()` di keygen masih menulis `DATABASE_URL` (drift lama, bukan dari sesi ini).
- `scripts/demo.sh` default `MOCKBANK_URL=http://localhost:8090` sehingga pada mesin ini ia menyentuh mockbank project lain untuk cek health (hanya health; transfer lewat worker memakai mockbank internal).
- Dua project compose berbeda berbagi folder asal: `blockchain` (yang saya pakai, nama folder) dan `golang-blockchain` (stack lama user). Nama volume berbeda (`blockchain_*` vs `golang-blockchain_*`).

### Gotcha tooling yang sempat memakan waktu

- zsh: `grep --include=*.go` tanpa kutip gagal ("no matches found"); selalu kutip `'*.go'`. macOS `sed -i ''` wajib untuk edit in-place.
- LSP/diagnostik IDE memberi error basi setelah refactor besar; sumber kebenaran adalah `go build ./... && go vet ./...`.
- Saran linter yang saya ikuti: `strings.FieldsSeq`, `maps.Clone`, `sync.WaitGroup.Go` (Go 1.25+, dipakai di `consensus.go` dan test).
- `docker compose up` tanpa override port gagal di mesin ini (5432/8090 dipakai); setiap sesi baru harus `export` variabel port di atas.
- Mempool tx kedaluwarsa 10 menit dan toleransi masa depan 30 dtk (`txMaxAgeMs`, `txMaxFutureMs` di `validator.go`): test dengan jam palsu harus menjaga `nowMs` konsisten.

## Code Analysis

- `Consensus.ProduceBlockOnce(ctx)`: `IsValidator()` → `produceMu` → prune mempool → `height=head+1` → `LockedBlock(height)`; jika tidak ada: `adoptPeerLock` (GetLock ke semua validator peer, pilih hash terbanyak, validasi `ValidateProposal` + `checkProposerSignature`) atau bangun kandidat baru (`BuildCandidateBlock`, proposer menandatangani, `Signatures=[proposerVote]`) → `tryLock` → kumpulkan vote (tanda tangan yang sudah ada di blok + vote sendiri + `ProposeBlock` ke validator peer via `fanOut`) → jika `len(votes) >= set.Quorum()` → `CommitBlock(ValidateCommit)` → broadcast `CommitBlock` ke validator peer. Dipanggil langsung oleh test (tanpa cek slot), `Run` hanya memanggil bila `IsLeader()`.
- `fanOut(ctx, peers, fn)`: goroutine per peer via `sync.WaitGroup.Go` (Go ≥1.25), tiap panggilan dibatasi `proposeTimeout`, menunggu semua selesai.
- `HandlePropose`: harus `IsValidator`, `ValidateProposal`, `checkProposerSignature`, `tryLock`, `SignVote`. Urutan penting: lock hanya diset setelah validasi lolos.
- `tryLock(block)`: lock pada height yang sama dengan hash beda → `CodedError ErrCodeLocked`; menulis `LockFile` (tmp + rename) sebelum menetapkan `c.lock`.
- `AddPeer(id,url,trusted)`: tolak id kosong, diri sendiri; untuk `!trusted`: tolak jika id sudah ada, id anggota validator set, atau sudah ada ≥ 8 peer non-validator.
- `validatorPeers()`: dari `Validators().Members()` kecuali diri sendiri; URL dari address book dulu, lalu `ValidatorInfo.URL`.
- `ValidatorSet` (`mu` RWMutex, `state *validatorState{members, applications, keys, votes}`): `IsMember`, `MemberKey`, `knownKey` (privat, append-only), `Members()` (terurut id), `Quorum()`, `Snapshot()`. `validatorState.apply(tx)` dijalankan pada klon (`maps.Clone`); hitungan suara hanya dari voter yang masih anggota; setelah ADD/REJECT/REMOVE semua suara kandidat dihapus.
- `governanceExecutor.Execute(txs, ts)`: klon state → apply tx governance → inner executor untuk sisanya → gabung receipt → `commit` menjalankan inner commit + set swap. Dipasang otomatis oleh `NewChain`; `VerifyFromStore` membuat `NewValidatorSet` + `NewValidator` + executor baru (tidak menyentuh state live).
- `Validator.signerKey(tx)`: JOIN → `parseJoin` (pola id `^[A-Za-z0-9._-]{1,64}$`, `validator_id==tx.Signer`, key base64 valid, URL http(s)) dan bukan genesis signer; VOTE → `parseVote` + `knownKey(tx.Signer)`; lainnya → genesis signers + `IsTxTypeAllowed`.
- `Validator.ValidateBlock`: proposer harus `set.IsMember`; quorum `ValidateQuorumVotes` memakai `set.MemberKey` + `set.Quorum()` pada state *sebelum* blok.
- `NodeApp` menyimpan `nodeID` dan `privKey` (untuk `submitGovernanceTx` → `NewGovernanceTx` → `Consensus.SubmitTx`). Router `/p2p` memakai `NodeKeyMiddleware` hanya jika `!p2pPublic`.
- `NewGovernanceTx(chainID, txType, signer, payload, priv, nowMs)`: nonce = `crypto/rand.Text()`, `ActorRole = RoleSystem`, payload = `json.Marshal` (otomatis kanonik).
- Hal yang sengaja tidak diubah: `smartcontract` engine, `HashBlockHeader` (tanda tangan di luar hash), `HeadInfo.LeaderID` (kini = slot leader sekarang, supaya `explorer.NodeStatus.Leader` tetap benar).

## Files Changed

### Source code
- `internal/blockchain/validatorset.go` (baru) — validator set, tx governance, `governanceExecutor`, `NewGovernanceTx`.
- `internal/blockchain/consensus.go` — ditulis ulang: slot leader, lock, relay, adopsi lock, `fanOut`, AddPeer/Peers/validatorPeers, `ErrCodeLocked`, `PeerClient` (RelayTx, GetLock).
- `internal/blockchain/validator.go` — `Validator{genesis,set}`, `signerKey`, proposer = anggota set, quorum dinamis.
- `internal/blockchain/chain.go` — `NewChain(genesis, store, executor)`, `Validators()`, `VerifyFromStore` dengan set sendiri.
- `internal/blockchain/sync.go` — sumber sync = `Peers()` ∪ `validatorPeers()`.
- `internal/blockchain/genesis.go` — field `SeedNodes map[string]string json:"seed_nodes,omitempty"`.
- `internal/p2p/discovery.go` (baru) — bootstrap, DNS TXT, peers file.
- `internal/app/node.go` — `NodeDeps` (P2PPublic, PublicURL, RoundTimeout, LockFile; LeaderID dihapus), bootstrap + cek key validator, `runPeerExchange`, route `/p2p/*`, handler relay/lock/validators/apply/vote.
- `internal/nodeclient/client.go` — `GetHead`/`GetBlocks`/`ProposeBlock`/`CommitBlock` → `/p2p/...`, `RelayTx`, `GetLock`, `GetPeers(ctx,url,advertise)`.
- `internal/config/config.go` — field/default baru, `LEADER_ID` dihapus, turunan `PeersFile`/`LockFile` dari `BLOCKS_DIR`.
- `cmd/keygen/main.go` — flag `-node`, `seed_nodes`, `PUBLIC_URL`, tanpa `LEADER_ID`.

### Tests
- `internal/blockchain/validatorset_test.go` (baru), `internal/p2p/discovery_test.go` (baru).
- `internal/blockchain/consensus_test.go`, `internal/blockchain/chain_test.go`, `internal/app/node_cluster_test.go`, `internal/config/config_test.go` — disesuaikan + test baru (lihat Evidence).

### Config / deployment
- `deployments/genesis.json` — `seed_nodes` node1–3 (`http://nodeN:9000`).
- `deployments/env/node1..3.env` — `LEADER_ID` dihapus, `PUBLIC_URL` ditambah.
- `deployments/env/observer1.env`, `deployments/env/lembaga-x.env` (baru).
- `docker-compose.yml` — service `observer1`, `lembaga-x`, volume baru.

### Docs
- `README.md`, `docs/architecture.md`, `docs/security.md` diperbarui. `docs/api.md` belum.

## User Feedback & Preferences

- Bahasa Indonesia untuk semua percakapan; jawaban saya juga dalam bahasa Indonesia. Permintaan pertama: *"buatlah blockchain ini agar bisa dikelola oleh lembaga lain dengan dnsseed (berisi node validator) atau bisa orang lain juga bisa menjadi nodes seperti bitcoin tapi tetap sesuaikan untuk kebutuhan project."*
- Permintaan kedua: *"buatlah blockchain ini tidak hanya node1,node2,node3 tapi bisa juga orang luar menjadi sebuah node untuk validator seperti bitcoin"* → user menginginkan keterbukaan ala Bitcoin tetapi menerima rekomendasi saya (persetujuan mayoritas + leader bergiliran) lewat AskUserQuestion.
- Pertanyaan praktis: *"saya ingin test dengan menjalankan node di sini dan di komputer lain tapi lokal, bagaimana?"* → user menguji lewat 2 komputer di LAN; ia lebih butuh panduan langkah-demi-langkah dan perintah konkret daripada teori.
- Pola jawaban yang diterima: ringkas, ada tabel/daftar, ada bagian "yang perlu Anda ketahui" tentang trade-off dan hal yang belum diuji. Jangan klaim hasil yang tidak diuji.
- Model sesi: user menjalankan `/model` → Sonnet 5.5 (default baru). Mode "ponytail" aktif lewat hook SessionStart: kerjakan perubahan terkecil yang lengkap, jangan tambah fitur tak diminta, akhiri jawaban dengan 1–2 baris "apa yang dilewati / risiko". Instruksi global `~/.claude/CLAUDE.md`: `/graphify` memicu skill graphify (tidak dipakai sesi ini).
- Konteks mesin user: ada stack Docker lain (`golang-blockchain-*`) di port default; jangan mematikan atau membersihkannya.

## Where We're Going

1. **Commit pekerjaan ini** (belum ada commit). Pisahkan idealnya jadi 2 commit: (a) peer discovery + observer, (b) validator terbuka + leader bergiliran. Jangan commit `../web/`, dan jangan commit key lain; `lembaga-x.env` dan semua `deployments/env` adalah key dev.
2. **Adaptasi explorer/API/UI**: `internal/explorer/handler.go` (baris sekitar 180–200) membaca `NODE_URLS` statis; perlu mengambil daftar validator dari `GET /p2p/validators` (atau menambah endpoint publik) dan menampilkan applications/votes. `../web/app/data.ts` dan `../web/app/panels.tsx` menyebut "leader".
3. **Uji 2 komputer di LAN** (skenario A observer di PC2, skenario B node3 pindah ke PC2); lalu tambahkan skrip/dokumen untuk `PEERS` berbasis IP.
4. **Perbarui `docs/api.md`** (hapus `ERR_LEADER_UNAVAILABLE` dari daftar 503, tambah endpoint `/p2p/*` dan `/internal/validators/*`) dan `plan.md` Section 18 (Decision Log) dengan keputusan sesi ini.
5. **Perbaiki `scripts/demo.sh` / `wait-healthy.sh`**: gerbang "3 validator online" kini salah untuk jaringan dinamis (gunakan kuorum, bukan 3).
6. Opsional: rate-limit atau batas jumlah `applications` (spam JOIN di `/p2p/tx` mode publik), persist lock di mode Postgres tanpa `LOCK_FILE`, uji DNS seed dengan domain sungguhan.

## Risks & Blockers

- **CFT, bukan BFT**: validator yang sengaja vote ganda bisa memicu fork. Selain itu ada deadlock langka: bila ≥3 ronde berturut-turut gagal dengan suara terpecah ke blok berbeda (mis. N=4, kuorum 3, lock A{v1}, B{v2}, C{v3}, v4 bebas → maksimum 2 < 3), chain macet di height itu. Solusi penuh butuh protokol seperti Tendermint (polka).
- **Menambah validator menaikkan kuorum**: N=4 → kuorum 3; dua validator offline menghentikan chain. Validator yang sering offline menurunkan ketersediaan.
- **Mode publik (`P2P_PUBLIC=true`)** membuka `/p2p/tx`: siapa pun bisa mengirim JOIN (spam on-chain, mempool maks 10.000). `REJECT` membersihkan, tetapi butuh suara mayoritas. Mode publik juga membuka nomor rekening tanpa masking.
- **Upgrade serentak**: node versi lama tidak kompatibel (RPC konsensus pindah, `LEADER_ID` hilang). Chain lama bisa direplay (test replay lulus), tetapi replay chain lama di bawah kode baru belum saya coba pada volume nyata (volume dihapus oleh `down -v`).
- **Selisih jam antar mesin** memengaruhi `round`/slot dan validasi timestamp proposal (±30 dtk).
- Env dev: LSP sering melaporkan diagnostik basi ("not enough arguments in call to NewChain" dll.) padahal `go build`/`go vet` bersih; abaikan, jalankan `go vet ./...`.

## Open Questions

- Apakah user ingin validator baru otomatis tampil di UI `../web` (dan siapa pemilik pekerjaan UI itu, sebab `../web/` untracked dan bukan dari saya)?
- Bagaimana ingin menyebarkan `NODE_API_KEY` vs `P2P_PUBLIC` untuk lembaga nyata: konsorsium dengan kunci bersama atau mode publik dengan masking data?
- Perlu batas jumlah/umur `applications` dan mekanisme withdraw oleh pemohon sendiri?
- Perlu transaksi untuk mengubah `url` validator setelah join (saat ini ganti alamat = `PEERS` di node lain atau REMOVE + join ulang)?

## Quick Start for Next Session

```bash
cd /Users/alfaridzi/dev/lomba/blockchain/blockchain

# Reference docs
#   docs/architecture.md (section "Jaringan Node Multi-Lembaga & Peer Discovery"), docs/security.md, plan.md (Section 13 invariant, 18 Decision Log)

# Key files to read first
#   internal/blockchain/consensus.go     (slot leader, lock, ProduceBlockOnce, AddPeer)
#   internal/blockchain/validatorset.go  (tx governance, governanceExecutor)
#   internal/blockchain/validator.go     (signerKey, ValidateBlock)
#   internal/app/node.go                 (router /p2p, /internal/validators/*, runPeerExchange)
#   internal/p2p/discovery.go            (Bootstrap, DNS TXT)

# Verify current state (semua harus hijau)
go vet ./... && go test -race ./...
git status -s   # 21 modified + 6 untracked path, belum ada commit

# Stack Docker yang masih jalan (project "blockchain"); ganti port bila perlu
export POSTGRES_PORT=15433 NODE1_PORT=19001 NODE2_PORT=19002 NODE3_PORT=19003 MOCKBANK_PORT=18090 API_PORT=18080 OBSERVER1_PORT=19010 LEMBAGA_X_PORT=19020
docker compose --profile outsider --profile observer ps
K='X-Node-Key: dev-node-key'
curl -s -H "$K" localhost:19001/p2p/validators | jq '.data'
curl -s -H "$K" localhost:19020/internal/chain/verify | jq .data

# Alur validator baru dari nol
go run ./cmd/keygen -node lembaga-y
curl -s -H "$K" -H 'Content-Type: application/json' -X POST http://<node-baru>/internal/validators/apply -d '{"url":"http://<url-publik>","organization":"Lembaga Y"}'
curl -s -H "$K" -H 'Content-Type: application/json' -X POST localhost:19001/internal/validators/vote -d '{"candidate_id":"lembaga-y","action":"ADD"}'

# Next action
# Commit pekerjaan (dua commit logis, tanpa ../web/), lalu adaptasi explorer/UI agar menampilkan validator set dari /p2p/validators.
```
