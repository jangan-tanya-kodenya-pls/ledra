// DNS Seed untuk jaringan blockchain P2P.
// Alur: bootstrapIPs -> crawler (TCP health-check) -> PeerManager -> DNS handler (A record acak).
package main

import (
	"context"
	"flag"
	"log"
	"math/rand/v2"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

const (
	maxAnswers = 10 // maksimal IP per respons DNS
	recordTTL  = 60 // detik
)

// ---------- Peer Manager (thread-safe) ----------

type PeerManager struct {
	mu     sync.RWMutex
	peers  map[string]time.Time // IP -> last seen (zero = belum pernah aktif)
	pinned map[string]bool      // bootstrap IP: tidak pernah dihapus, hanya ditandai tidak aktif
}

func NewPeerManager(bootstrap []string) *PeerManager {
	pm := &PeerManager{peers: map[string]time.Time{}, pinned: map[string]bool{}}
	for _, ip := range bootstrap {
		pm.peers[ip] = time.Time{}
		pm.pinned[ip] = true
	}
	return pm
}

// Add mendaftarkan IP baru (belum aktif sampai crawler berhasil menghubunginya).
func (pm *PeerManager) Add(ip string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if _, ok := pm.peers[ip]; !ok {
		pm.peers[ip] = time.Time{}
	}
}

// Known mengembalikan salinan semua IP terdaftar.
func (pm *PeerManager) Known() []string {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	out := make([]string, 0, len(pm.peers))
	for ip := range pm.peers {
		out = append(out, ip)
	}
	return out
}

// MarkAlive memperbarui last seen.
func (pm *PeerManager) MarkAlive(ip string) {
	pm.mu.Lock()
	pm.peers[ip] = time.Now()
	pm.mu.Unlock()
}

// MarkDead: node bootstrap hanya di-nol-kan (tetap dipindai), node lain dihapus.
func (pm *PeerManager) MarkDead(ip string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if pm.pinned[ip] {
		pm.peers[ip] = time.Time{}
	} else {
		delete(pm.peers, ip)
	}
}

// Alive mengembalikan IP aktif (yang pernah berhasil dicek) dalam urutan acak, maksimal n.
func (pm *PeerManager) Alive(n int) []string {
	pm.mu.RLock()
	var out []string
	for ip, seen := range pm.peers {
		if !seen.IsZero() {
			out = append(out, ip)
		}
	}
	pm.mu.RUnlock()
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ---------- Network Crawler ----------

type Crawler struct {
	pm       *PeerManager
	p2pPort  string
	interval time.Duration
	timeout  time.Duration
}

func (c *Crawler) Run(ctx context.Context) {
	c.scan(ctx) // pindai langsung saat start, jangan menunggu tick pertama
	t := time.NewTicker(c.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.scan(ctx)
		}
	}
}

// scan memeriksa semua node secara paralel dan menunggu sampai selesai.
func (c *Crawler) scan(ctx context.Context) {
	var wg sync.WaitGroup
	for _, ip := range c.pm.Known() {
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			if c.check(ctx, ip) {
				c.pm.MarkAlive(ip)
			} else {
				c.pm.MarkDead(ip)
			}
		}(ip)
	}
	wg.Wait()
	log.Printf("crawler: %d/%d node aktif", len(c.pm.Alive(1<<30)), len(c.pm.Known()))
}

func (c *Crawler) check(ctx context.Context, ip string) bool {
	d := net.Dialer{Timeout: c.timeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, c.p2pPort))
	if err != nil {
		return false
	}
	defer conn.Close()

	// TODO(handshake): tambahkan handshake protokol P2P kustom di sini, mis.
	//   conn.SetDeadline(time.Now().Add(c.timeout))
	//   conn.Write(buildVersionMessage())   // magic bytes + pesan `version`
	//   resp := readMessage(conn)           // tunggu `verack`/`version` balasan
	//   if !validMagic(resp) { return false }
	// Opsional: kirim `getaddr` lalu pm.Add(ip) untuk setiap alamat peer yang diterima.
	return true
}

// ---------- DNS Server ----------

func dnsHandler(pm *PeerManager, seedDomain string) dns.HandlerFunc {
	seed := dns.CanonicalName(seedDomain)
	return func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(r)
		m.Authoritative = true

		if len(r.Question) != 1 || dns.CanonicalName(r.Question[0].Name) != seed {
			m.Rcode = dns.RcodeRefused
		} else if q := r.Question[0]; q.Qtype == dns.TypeA {
			for _, ip := range pm.Alive(maxAnswers) {
				m.Answer = append(m.Answer, &dns.A{
					Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: recordTTL},
					A:   net.ParseIP(ip).To4(),
				})
			}
		}
		if err := w.WriteMsg(m); err != nil {
			log.Printf("dns: write: %v", err)
		}
	}
}

// ---------- main ----------

func main() {
	dnsPort := flag.String("dnsPort", "5353", "port UDP DNS server")
	seedDomain := flag.String("seedDomain", "seed.lokal.test.", "domain seed yang dilayani")
	p2pPort := flag.String("p2pPort", "8333", "port P2P node yang dicek crawler")
	bootstrap := flag.String("bootstrapIPs", "127.0.0.1", "IPv4 awal untuk dipindai, dipisah koma")
	interval := flag.Duration("crawlInterval", 30*time.Second, "jeda antar pemindaian")
	timeout := flag.Duration("dialTimeout", 3*time.Second, "timeout koneksi TCP per node")
	flag.Parse()

	var ips []string
	for _, s := range strings.Split(*bootstrap, ",") {
		s = strings.TrimSpace(s)
		if ip := net.ParseIP(s); ip == nil || ip.To4() == nil {
			log.Fatalf("bootstrapIP tidak valid (harus IPv4): %q", s)
		}
		ips = append(ips, s)
	}

	pm := NewPeerManager(ips)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	go (&Crawler{pm: pm, p2pPort: *p2pPort, interval: *interval, timeout: *timeout}).Run(ctx)

	srv := &dns.Server{Addr: ":" + *dnsPort, Net: "udp", Handler: dnsHandler(pm, *seedDomain)}
	go func() { <-ctx.Done(); srv.Shutdown() }()
	log.Printf("dns seed: %s di udp/%s, p2p port %s, bootstrap %v", *seedDomain, *dnsPort, *p2pPort, ips)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
