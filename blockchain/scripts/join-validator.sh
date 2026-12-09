#!/usr/bin/env bash
# Jalankan mesin ini sebagai validator dari awal: cek peer, build, buat identitas, start node,
# tunggu sinkron, lalu apply on-chain. Validator yang sudah ada tetap harus memberi suara ADD
# (perintahnya dicetak di akhir).
#
#   ./scripts/join-validator.sh [up|status|stop]
#
# Nilai yang belum diset lewat environment akan ditanyakan (butuh terminal interaktif). Tanpa terminal,
# set semuanya lewat environment. Hanya butuh bash, curl, grep, sed, dan go (untuk build).
#   NODE_ID, PEERS, PUBLIC_URL, HTTP_PORT, NODE_API_KEY, GENESIS_FILE, ORGANIZATION, DATA_DIR,
#   DNS_RESOLVER, DNS_SEED_PORTS, NO_APPLY=1 (hanya jadi observer), YES=1 (lewati konfirmasi), SYNC_TIMEOUT_SECS
# Dipakai juga di dalam container (target "validator" di deployments/Dockerfile, yang mengisi
#   IN_DOCKER=1 FOREGROUND=1 SKIP_BUILD=1 DATA_DIR=/data): tanpa build, tanpa auto-deteksi IP,
#   node dipertahankan di foreground, dan konfigurasi tersimpan dipakai tanpa bertanya.
# Windows: jalankan lewat Docker (docs/join-network.md); skrip ini tidak mendukung Git Bash.
#
# Peer: kosongkan PEERS untuk menemukan jaringan lewat DNS seed seed.lokal.test (jalankan dnsseed/, lihat
# docs/join-network.md). Seed harus mengembalikan SEMUA validator saat ini. Atau isi PEERS manual
# (id=url,...) yang selalu dipakai lebih dulu: validator genesis tidak punya URL di chain, jadi node ini
# hanya bisa kirim/terima suara dengan validator yang dikenalnya dari DNS seed atau PEERS.
set -euo pipefail
cd "$(dirname "$0")/.."

CMD="${1:-up}"
die() { echo "ERROR: $*" >&2; exit 1; }
say() { echo "==> $*"; }
case "$CMD" in up | status | stop) ;; *) die "pemakaian: $0 [up|status|stop]" ;; esac
case "$(uname -s)" in MINGW* | MSYS* | CYGWIN*) die "Windows: jalankan lewat Docker (lihat docs/join-network.md), bukan skrip bash ini" ;; esac

lan_ip() { [ "${IN_DOCKER:-0}" != 1 ] || return 0; ipconfig getifaddr en0 2>/dev/null || hostname -I 2>/dev/null | { read -r first _; echo "$first"; } || true; }

# --- input ---------------------------------------------------------------------------------------
# Bertanya hanya di terminal interaktif. Di container, konfigurasi yang sudah tersimpan dipakai apa adanya,
# karena container yang dijalankan ulang dengan -t punya terminal tetapi tidak ada yang mengetik.
interactive() { [ -t 0 ] && ! { [ "${IN_DOCKER:-0}" = 1 ] && [ -f "${DATA_DIR:-/nonexistent}/node.env" ]; }; }
# ask VAR "pertanyaan" "default": lewati bila VAR sudah diset; tanya bila interaktif; selain itu pakai default.
ask() { # argumen ke-4 "opsional": jawaban kosong diterima
  local var=$1 prompt=$2 def=${3:-} ans=
  if [ -z "${!var:-}" ]; then
    if interactive; then
      read -r -p "$prompt${def:+ [$def]}: " ans
    fi
    printf -v "$var" '%s' "${ans:-$def}"
  fi
  [ -n "${!var}" ] || [ "${4:-}" = opsional ] || die "$var wajib diisi (set lewat environment atau jalankan di terminal interaktif)"
}
# saved KEY: nilai dari node.env hasil jalan sebelumnya (jadi default saat dijalankan ulang).
saved() { [ -f "$DATA_DIR/node.env" ] || return 0; sed -n "s/^$1=//p" "$DATA_DIR/node.env" | head -1; }

if [ -z "${NODE_ID:-}" ] && [ -n "${DATA_DIR:-}" ]; then NODE_ID=$(saved NODE_ID); fi
ask NODE_ID "ID node (huruf, angka, . _ - ; maks 64)" ""
[[ "$NODE_ID" =~ ^[A-Za-z0-9._-]{1,64}$ ]] || die "NODE_ID harus sesuai [A-Za-z0-9._-]{1,64}"
DATA_DIR="${DATA_DIR:-data/validator-$NODE_ID}"
case "$DATA_DIR" in /*) ;; *) DATA_DIR="$PWD/$DATA_DIR" ;; esac
PID_FILE="$DATA_DIR/node.pid"

saved_port=$(saved HTTP_ADDR); saved_port=${saved_port##*:}
ask HTTP_PORT "Port HTTP node ini" "${saved_port:-9000}"
def_key=$(saved NODE_API_KEY)
ask NODE_API_KEY "NODE_API_KEY jaringan (harus sama dengan validator lain)" "${def_key:-dev-node-key}"
SYNC_TIMEOUT_SECS="${SYNC_TIMEOUT_SECS:-180}"
NO_APPLY="${NO_APPLY:-0}"

if [ "$CMD" = up ]; then
  ask PEERS "Alamat SEMUA validator (id=url,id=url,...); kosongkan untuk pakai DNS seed seed.lokal.test" "$(saved PEERS)" opsional
  if [ -z "$PEERS" ]; then
    ask DNS_RESOLVER "Server DNS seed (host:port, mis. 192.168.1.5:5353); kosongkan untuk DNS sistem" "$(saved DNS_RESOLVER)" opsional
    def_ports=$(saved DNS_SEED_PORTS)
    ask DNS_SEED_PORTS "Port HTTP node yang dicoba pada tiap IP dari seed (pisah koma)" "${def_ports:-9000}"
  fi
  def_url=$(saved PUBLIC_URL)
  if [ -z "$def_url" ] && ip=$(lan_ip) && [ -n "$ip" ]; then def_url="http://$ip:$HTTP_PORT"; fi
  def_genesis=$(saved GENESIS_FILE)
  if [ -z "$def_genesis" ] && [ -f deployments/genesis.json ]; then def_genesis=deployments/genesis.json; fi
  ask PUBLIC_URL "Alamat publik node ini (harus terjangkau validator lain)" "$def_url"
  def_org=$(saved ORGANIZATION)
  ask ORGANIZATION "Nama organisasi" "${def_org:-$NODE_ID}"
  ask GENESIS_FILE "File genesis.json jaringan" "$def_genesis"
fi
PEERS="${PEERS:-}"; DNS_RESOLVER="${DNS_RESOLVER:-}"; DNS_SEED_PORTS="${DNS_SEED_PORTS:-9000}"
PUBLIC_URL="${PUBLIC_URL:-}"; GENESIS_FILE="${GENESIS_FILE:-}"; ORGANIZATION="${ORGANIZATION:-$NODE_ID}"

K="X-Node-Key: $NODE_API_KEY"
LOCAL="http://127.0.0.1:$HTTP_PORT"

# --- parsing JSON dengan bash murni (respons node satu baris, kunci terurut abjad) -------------------
get() { curl -sf -m 5 -H "$K" "$1"; }
# field KUNCI: nilai pertama dari "KUNCI":... di stdin (angka, true/false, atau string tanpa tanda kutip di dalamnya).
field() { { grep -oE "\"$1\":(\"[^\"]*\"|[^,}]*)" || true; } | head -1 | sed 's/^[^:]*://; s/^"//; s/"$//'; }
list_ids() { { grep -oE '"id":"[^"]*"' || true; } | sed 's/^"id":"//; s/"$//'; }
# seg KUNCI KUNCI_BERIKUTNYA: isi array KUNCI dari $SNAP (/p2p/validators: applications,quorum,...,validators,votes).
seg() { local s=${SNAP#*\"$1\":\[}; printf '%s' "${s%%\],\"$2\"*}"; }
snapshot() { SNAP=$(get "$LOCAL/p2p/validators") || die "tidak bisa membaca validator set dari node lokal"; }
running() { [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; }
status_of_me() { # member | applied | none; pakai $SNAP, jadi panggil snapshot dulu (bukan di dalam $(...))
  if seg validators votes | list_ids | grep -qx "$NODE_ID"; then echo member
  elif seg applications quorum | list_ids | grep -qx "$NODE_ID"; then echo applied
  else echo none; fi
}

case "$CMD" in
stop)
  if running; then kill "$(cat "$PID_FILE")" && rm -f "$PID_FILE" && say "node dihentikan"; else say "node tidak berjalan"; fi
  exit 0
  ;;
status)
  running || die "node tidak berjalan (jalankan: $0 up)"
  head=$(get "$LOCAL/p2p/head")
  echo "lokal  : height=$(field height <<<"$head") hash=$(field hash <<<"$head" | cut -c1-12) fork=$(field fork_detected <<<"$head")"
  snapshot
  echo "saya   : $(status_of_me)"
  echo "anggota: $(seg validators votes | list_ids | tr '\n' ' ') (kuorum $(field quorum <<<"$SNAP"))"
  echo "pemohon: $(seg applications quorum | list_ids | tr '\n' ' ')"
  votes=${SNAP#*\"votes\":}
  echo "suara  : ${votes%%\},\"error\"*}"
  exit 0
  ;;
esac

# --- validasi input (up) ---------------------------------------------------------------------------
[[ "$PUBLIC_URL" =~ ^https?://[^/[:space:]:]+(:[0-9]+)?$ ]] || die "PUBLIC_URL '$PUBLIC_URL' tidak valid (contoh: http://192.168.1.20:$HTTP_PORT)"
[[ "$HTTP_PORT" =~ ^[0-9]+$ ]] || die "HTTP_PORT harus angka"
[ -f "$GENESIS_FILE" ] || die "file genesis tidak ditemukan: $GENESIS_FILE (salin genesis.json milik jaringan)"
case "$GENESIS_FILE" in /*) ;; *) GENESIS_FILE="$PWD/$GENESIS_FILE" ;; esac
ENTRIES=()
if [ -n "$PEERS" ]; then
  IFS=',' read -ra ENTRIES <<<"$PEERS"
  for e in "${ENTRIES[@]}"; do
    [[ "$e" =~ ^[A-Za-z0-9._-]+=https?://[^/[:space:]]+$ ]] || die "entri PEERS '$e' salah (format id=http://host:port)"
  done
fi
[[ "$DNS_SEED_PORTS" =~ ^[0-9]+(,[0-9]+)*$ ]] || die "DNS_SEED_PORTS harus angka dipisah koma (mis. 9000 atau 9001,9002,9003)"
[ -z "$DNS_RESOLVER" ] || [[ "$DNS_RESOLVER" =~ ^[^/[:space:]:]+:[0-9]+$ ]] || die "DNS_RESOLVER '$DNS_RESOLVER' salah (format host:port)"
[ "${SKIP_BUILD:-0}" = 1 ] || command -v go >/dev/null || die "go dibutuhkan untuk build node (atau pakai versi Docker)"
command -v curl >/dev/null || die "curl dibutuhkan"

if interactive && [ "${YES:-0}" != 1 ]; then
  cat <<EOF

Ringkasan
  ID node       : $NODE_ID
  Alamat publik : $PUBLIC_URL (port lokal $HTTP_PORT)
  Organisasi    : $ORGANIZATION
  Peer          : ${PEERS:-DNS seed (resolver: ${DNS_RESOLVER:-sistem}, port node: $DNS_SEED_PORTS)}
  Genesis       : $GENESIS_FILE
  Data          : $DATA_DIR
  Daftar jadi validator: $([ "$NO_APPLY" = 1 ] && echo tidak || echo ya)
EOF
  read -r -p "Lanjutkan? [Y/n] " ok
  case "${ok:-y}" in [Yy]*) ;; *) die "dibatalkan" ;; esac
fi
[ "$NODE_API_KEY" != dev-node-key ] || echo "PERINGATAN: memakai NODE_API_KEY dev; hanya untuk LAN dev yang tepercaya" >&2

# --- langkah ---------------------------------------------------------------------------------------
target=0 reachable=0
[ -z "$PEERS" ] || say "memeriksa peer"
for e in ${ENTRIES[@]+"${ENTRIES[@]}"}; do
  h=$(get "${e#*=}/p2p/head" 2>/dev/null | field height || true)
  if [[ "$h" =~ ^[0-9]+$ ]]; then
    echo "    ${e%%=*} ${e#*=} terjangkau, height $h"
    reachable=1
    [ "$h" -le "$target" ] || target=$h
  else
    echo "    ${e%%=*} ${e#*=} TIDAK terjangkau (cek IP, port, firewall, NODE_API_KEY)" >&2
  fi
done
[ "$reachable" = 1 ] || [ -z "$PEERS" ] || die "tidak ada peer yang terjangkau"

mkdir -p "$DATA_DIR/blocks"
if [ "${SKIP_BUILD:-0}" = 1 ]; then
  [ -x bin/node ] && [ -x bin/keygen ] || die "SKIP_BUILD=1 tetapi bin/node atau bin/keygen tidak ada"
else
  say "build node dan keygen"
  mkdir -p bin
  go build -o bin/ ./cmd/node ./cmd/keygen
fi

ID_FILE="$DATA_DIR/identity.env"
if [ ! -s "$ID_FILE" ]; then
  say "membuat identitas $NODE_ID (disimpan di $ID_FILE; cadangkan, jangan dibagikan)"
  key=$(bin/keygen -node "$NODE_ID" | grep '^NODE_PRIVATE_KEY=') || die "keygen tidak mencetak key"
  (umask 077; printf '%s\n' "$key" >"$ID_FILE")
fi

chain_id=$(sed -n 's/^[[:space:]]*"chain_id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$GENESIS_FILE" | head -1)
[ -n "$chain_id" ] || die "chain_id tidak ditemukan di $GENESIS_FILE"
node_key=$(sed -n 's/^NODE_PRIVATE_KEY=//p' "$ID_FILE" | head -1)
[ -n "$node_key" ] || die "NODE_PRIVATE_KEY tidak ada di $ID_FILE"
# Catatan nilai terakhir (jadi default saat dijalankan ulang). Bukan untuk di-source: nilainya bisa berisi spasi atau kutip.
(
  umask 077
  cat >"$DATA_DIR/node.env" <<EOF
# dicatat oleh join-validator.sh; jangan di-source
HTTP_ADDR=:$HTTP_PORT
BLOCKS_DIR=$DATA_DIR/blocks
GENESIS_FILE=$GENESIS_FILE
CHAIN_ID=$chain_id
NODE_API_KEY=$NODE_API_KEY
NODE_ID=$NODE_ID
PUBLIC_URL=$PUBLIC_URL
PEERS=$PEERS
DNS_RESOLVER=$DNS_RESOLVER
DNS_SEED_PORTS=$DNS_SEED_PORTS
ORGANIZATION=$ORGANIZATION
NODE_PRIVATE_KEY=$node_key
EOF
)

# Di container, pid dari run sebelumnya bisa kebetulan dipakai proses lain; container baru selalu mulai bersih.
[ "${FOREGROUND:-0}" != 1 ] || rm -f "$PID_FILE"
if running; then
  say "node sudah berjalan (pid $(cat "$PID_FILE"))"
else
  say "menjalankan node (log: $DATA_DIR/node.log)"
  nohup env HTTP_ADDR=":$HTTP_PORT" BLOCKS_DIR="$DATA_DIR/blocks" GENESIS_FILE="$GENESIS_FILE" CHAIN_ID="$chain_id" \
    NODE_API_KEY="$NODE_API_KEY" NODE_ID="$NODE_ID" PUBLIC_URL="$PUBLIC_URL" PEERS="$PEERS" \
    DNS_RESOLVER="$DNS_RESOLVER" DNS_SEED_PORTS="$DNS_SEED_PORTS" NODE_PRIVATE_KEY="$node_key" \
    bin/node >>"$DATA_DIR/node.log" 2>&1 &
  echo $! >"$PID_FILE"
fi

deadline=$((SECONDS + 60))
until [ "$(get "$LOCAL/p2p/head" 2>/dev/null | field node_id || true)" = "$NODE_ID" ]; do
  running || { tail -5 "$DATA_DIR/node.log" >&2; die "node berhenti; lihat $DATA_DIR/node.log"; }
  [ "$SECONDS" -lt "$deadline" ] || die "node tidak menjawab di $LOCAL (port $HTTP_PORT dipakai proses lain?)"
  sleep 1
done

if [ -z "$PEERS" ]; then
  # Tanpa PEERS, node mencari peer sendiri lewat DNS seed; tunggu sampai ada yang menjawab.
  say "mencari peer lewat DNS seed seed.lokal.test (resolver: ${DNS_RESOLVER:-sistem}, port: $DNS_SEED_PORTS)"
  deadline=$((SECONDS + 30))
  while :; do
    found=""
    for e in $(get "$LOCAL/p2p/peers" 2>/dev/null | grep -oE '"[A-Za-z0-9._-]+":"https?://[^"]*"' | tr -d '"' | sed 's/:http/=http/' || true); do
      [ "${e%%=*}" != "$NODE_ID" ] || continue
      h=$(get "${e#*=}/p2p/head" 2>/dev/null | field height || true)
      [[ "$h" =~ ^[0-9]+$ ]] || continue
      found="$found ${e%%=*}"
      reachable=1
      [ "$h" -le "$target" ] || target=$h
    done
    [ "$reachable" = 1 ] && break
    [ "$SECONDS" -lt "$deadline" ] || die "DNS seed tidak memberi peer yang aktif. Cek: seed berjalan, DNS_RESOLVER, DNS_SEED_PORTS, NODE_API_KEY; atau isi PEERS manual. Log: $DATA_DIR/node.log"
    sleep 1
  done
  echo "    peer ditemukan:$found"
fi

say "sinkron sampai height >= $target"
deadline=$((SECONDS + SYNC_TIMEOUT_SECS))
while :; do
  lh=$(get "$LOCAL/p2p/head" | field height)
  [ "$lh" -ge "$target" ] && break
  [ "$SECONDS" -lt "$deadline" ] || die "sinkron habis waktu di height $lh (peer di $target). Genesis salah atau peer tak terjangkau; lihat $DATA_DIR/node.log"
  sleep 1
done
get "$LOCAL/internal/chain/verify" | grep -q '"valid":true' || die "verifikasi chain lokal gagal"
say "sinkron: height $lh, chain terverifikasi"

curl -sf -m 5 "$PUBLIC_URL/healthz" >/dev/null || echo "PERINGATAN: $PUBLIC_URL tidak terjangkau dari mesin ini; validator lain harus bisa menjangkaunya" >&2

snapshot
me=$(status_of_me)
if [ "$me" = member ]; then
  say "$NODE_ID sudah menjadi validator"
elif [ "$NO_APPLY" = 1 ]; then
  say "NO_APPLY=1: berjalan sebagai observer, tidak mendaftar"
elif [ "$me" = applied ]; then
  say "pendaftaran sudah ada on-chain; menunggu suara"
else
  say "mendaftar sebagai validator (url $PUBLIC_URL)"
  org=${ORGANIZATION//\\/\\\\}; org=${org//\"/\\\"}
  resp=$(curl -sf -m 10 -H "$K" -H 'Content-Type: application/json' -X POST "$LOCAL/internal/validators/apply" \
    -d "{\"url\":\"$PUBLIC_URL\",\"organization\":\"$org\"}") || die "permintaan apply gagal"
  hash=$(field tx_hash <<<"$resp")
  [ -n "$hash" ] || die "respons apply tidak berisi tx_hash: $resp"
  deadline=$((SECONDS + 30))
  while :; do
    tx=$(get "$LOCAL/internal/tx/$hash" 2>/dev/null || true)
    if [ "$(field status <<<"$tx")" = COMMITTED ]; then
      rec=${tx#*\"receipt\":}
      rstatus=$(field status <<<"$rec")
      echo "    tx $hash: $rstatus $(grep -oE '"codes":\[[^]]*\]' <<<"$rec" | head -1 | sed 's/^"codes"://' || true)"
      [ "$rstatus" = ACCEPTED ] || die "pendaftaran ditolak on-chain (lihat kode di atas; daftar kode ada di docs/join-network.md)"
      break
    fi
    [ "$SECONDS" -lt "$deadline" ] || die "tx $hash belum masuk blok setelah 30 detik; node ini terhubung ke validator?"
    sleep 1
  done
fi

snapshot
me=$(status_of_me)
if [ "$me" != member ]; then
  members=$(seg validators votes | list_ids | grep -c . || true)
  if [ "${IN_DOCKER:-0}" = 1 ]; then status_hint="docker exec <nama-container> $0 status"; else status_hint="NODE_ID=$NODE_ID $0 status"; fi
  cat <<EOF

Berikutnya: validator yang ada harus menyetujui $NODE_ID; ADD butuh $((members / 2 + 1)) suara.
Operator tiap validator menjalankan, ke node mereka sendiri:

  curl -s -H 'X-Node-Key: <NODE_API_KEY mereka>' -H 'Content-Type: application/json' \\
    -X POST <url-node-mereka>/internal/validators/vote -d '{"candidate_id":"$NODE_ID","action":"ADD"}'

Cek progres: $status_hint
EOF
else
  say "selesai: $NODE_ID adalah validator dan akan mengusulkan dan memberi suara pada gilirannya"
fi

if [ "${FOREGROUND:-0}" = 1 ]; then
  pid=$(cat "$PID_FILE")
  trap 'stopping=1; kill "$pid" 2>/dev/null || true' TERM INT
  say "node berjalan di foreground (Ctrl+C atau docker stop untuk berhenti); log node:"
  tail -n 0 -F "$DATA_DIR/node.log" &
  while kill -0 "$pid" 2>/dev/null; do sleep 1; done
  [ "${stopping:-0}" = 1 ] && exit 0
  die "node berhenti; lihat log di atas"
fi
