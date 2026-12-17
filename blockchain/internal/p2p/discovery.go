// Package p2p finds peers the way Bitcoin nodes first do: by asking DNS seeds. A seed (see dnsseed/)
// answers with the IPs of live nodes; each IP is then probed for its node id. There is no peers file,
// no configured peer list and no gossip: the DNS seed is the only source, and it is asked again
// periodically.
package p2p

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

// DefaultDNSSeed is the seed domain shipped with the node; override with DNS_SEEDS.
const DefaultDNSSeed = "dnsseed.ledra.web.id"

// ProbeTimeout bounds each node probe so one dead IP cannot stall discovery.
const ProbeTimeout = 3 * time.Second

// LookupHostFunc resolves DNS A/AAAA records (Resolver.LookupHost in production).
type LookupHostFunc func(ctx context.Context, name string) ([]string, error)

// ProbeFunc asks the node serving base ("http://ip:port") for its node id.
type ProbeFunc func(ctx context.Context, base string) (string, error)

// Sources configures one discovery round.
type Sources struct {
	DNSSeeds   []string
	LookupHost LookupHostFunc
	Probe      ProbeFunc
	SeedPorts  []string // HTTP ports tried on every IP; A records carry no port
	Logger     *slog.Logger
}

// Discover resolves every seed to IPv4 addresses, probes every ip:port pair concurrently, and returns
// id -> URL for the nodes that answered. Several ports are what let several nodes on one IP (the
// single-host dev layout) be found; with one node per IP use a single port.
func Discover(ctx context.Context, src Sources) map[string]string {
	logger := src.Logger
	if logger == nil {
		logger = slog.Default()
	}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		peers = map[string]string{}
	)
	for _, seed := range src.DNSSeeds {
		addrs, err := src.LookupHost(ctx, seed)
		if err != nil {
			logger.Warn("p2p: DNS seed lookup failed", slog.String("seed", seed), slog.Any("error", err))
			continue
		}
		for _, addr := range addrs {
			if ip := net.ParseIP(addr); ip == nil || ip.To4() == nil {
				continue
			}
			for _, port := range src.SeedPorts {
				base := "http://" + net.JoinHostPort(addr, port)
				wg.Add(1)
				go func() {
					defer wg.Done()
					pctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
					defer cancel()
					id, err := src.Probe(pctx, base)
					if err != nil || id == "" {
						return
					}
					mu.Lock()
					if _, exists := peers[id]; !exists {
						peers[id] = base
					}
					mu.Unlock()
				}()
			}
		}
	}
	wg.Wait()
	return peers
}

// NewHTTPProbe returns a ProbeFunc that reads node_id from GET /p2p/head, sending key as X-Node-Key
// because /p2p is key-gated unless the network runs with P2P_PUBLIC.
func NewHTTPProbe(key string) ProbeFunc {
	client := &http.Client{}
	return func(ctx context.Context, base string) (string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/p2p/head", nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("X-Node-Key", key)
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("probe %s: status %d", base, resp.StatusCode)
		}
		var body struct {
			Data struct {
				NodeID string `json:"node_id"`
			} `json:"data"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<16)).Decode(&body); err != nil {
			return "", err
		}
		return body.Data.NodeID, nil
	}
}

// NewResolver returns a resolver that sends every query to server ("host:port"), for a seed on a
// non-standard DNS port. The system resolver cannot do that, and a pure-Go build ignores /etc/resolver.
// An empty server returns the system resolver.
func NewResolver(server string) *net.Resolver {
	if server == "" {
		return net.DefaultResolver
	}
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, server)
		},
	}
}
