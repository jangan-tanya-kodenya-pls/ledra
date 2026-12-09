package p2p_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/p2p"
)

func TestBootstrapPriorityOrder(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	seeds := map[string]string{"node1": "http://seed-node1:9000"}
	dns := func(_ context.Context, name string) ([]string, error) {
		if name == "seed.kemenkeu.example" {
			return []string{"node1=https://n1.kemenkeu.example node2=https://n2.bpk.example", "bad-record ftp=ftp://x"}, nil
		}
		return nil, errors.New("NXDOMAIN")
	}
	file := filepath.Join(t.TempDir(), "peers.json")

	// 1. Empty peers file + DNS seeds -> DNS wins (bad records and failing seeds skipped).
	got := p2p.Bootstrap(context.Background(), p2p.Sources{
		PeersFile: file, DNSSeeds: []string{"down.example", "seed.kemenkeu.example"},
		SeedNodes: seeds, LookupTXT: dns, Logger: logger,
	})
	assert.Equal(t, map[string]string{"node1": "https://n1.kemenkeu.example", "node2": "https://n2.bpk.example"}, got)

	// 2. All DNS seeds down -> genesis seed nodes.
	got = p2p.Bootstrap(context.Background(), p2p.Sources{
		PeersFile: file, DNSSeeds: []string{"down.example"}, SeedNodes: seeds, LookupTXT: dns, Logger: logger,
	})
	assert.Equal(t, seeds, got)

	// 3. Peers file present -> used first, DNS never consulted.
	require.NoError(t, p2p.SavePeersFile(file, map[string]string{"obs1": "http://obs1:9000"}))
	got = p2p.Bootstrap(context.Background(), p2p.Sources{
		PeersFile: file, DNSSeeds: []string{"seed.kemenkeu.example"}, SeedNodes: seeds, Logger: logger,
		LookupTXT: func(context.Context, string) ([]string, error) { t.Fatal("DNS must not be queried"); return nil, nil },
	})
	assert.Equal(t, map[string]string{"obs1": "http://obs1:9000"}, got)
}

func TestParseEntryRejectsNonHTTP(t *testing.T) {
	t.Parallel()

	id, u, err := p2p.ParseEntry(" node1 = https://n1.example:9000/ ")
	require.NoError(t, err)
	assert.Equal(t, "node1", id)
	assert.Equal(t, "https://n1.example:9000", u)

	for _, bad := range []string{"node1", "=http://x", "node1=file:///etc/passwd", "node1=http://"} {
		_, _, err := p2p.ParseEntry(bad)
		assert.Error(t, err, bad)
	}
}

func TestDNSSeedARecordsAreProbedOnEveryPort(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	lookup := func(_ context.Context, name string) ([]string, error) {
		if name == "seed.lokal.test" {
			return []string{"10.0.0.5", "fe80::1", "10.0.0.9"}, nil // IPv6 is skipped, 10.0.0.9 is dead
		}
		return nil, errors.New("NXDOMAIN")
	}
	probe := func(_ context.Context, base string) (string, error) {
		ids := map[string]string{"http://10.0.0.5:9001": "node1", "http://10.0.0.5:9002": "node2", "http://10.0.0.5:9003": "node3"}
		if id, ok := ids[base]; ok {
			return id, nil
		}
		return "", errors.New("connection refused")
	}

	got := p2p.QueryDNSSeedIPs(context.Background(), []string{"down.example", "seed.lokal.test"}, lookup, probe,
		[]string{"9001", "9002", "9003", "9004"}, logger)
	assert.Equal(t, map[string]string{
		"node1": "http://10.0.0.5:9001", "node2": "http://10.0.0.5:9002", "node3": "http://10.0.0.5:9003",
	}, got)

	// Bootstrap: A-record discovery feeds the DNS step, explicit TXT entries win on a clashing id,
	// and a seed that resolves to nothing falls through to the genesis seed nodes.
	txt := func(_ context.Context, name string) ([]string, error) {
		if name == "seed.lokal.test" {
			return []string{"node1=https://n1.example"}, nil
		}
		return nil, errors.New("NXDOMAIN")
	}
	b := p2p.Sources{
		PeersFile: filepath.Join(t.TempDir(), "peers.json"), DNSSeeds: []string{"seed.lokal.test"},
		LookupTXT: txt, LookupHost: lookup, Probe: probe, SeedPorts: []string{"9001", "9002"}, Logger: logger,
	}
	assert.Equal(t, map[string]string{"node1": "https://n1.example", "node2": "http://10.0.0.5:9002"},
		p2p.Bootstrap(context.Background(), b))

	b.DNSSeeds = []string{"down.example"}
	b.SeedNodes = map[string]string{"node1": "http://seed-node1:9000"}
	assert.Equal(t, b.SeedNodes, p2p.Bootstrap(context.Background(), b))
}

func TestHTTPProbeReadsNodeIDAndSendsKey(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.URL.Path != "/p2p/head" || r.Header.Get("X-Node-Key") != "secret" {
			w.WriteHeader(nethttp.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"node_id":"node7","height":3},"error":null}`))
	}))
	defer srv.Close()

	id, err := p2p.NewHTTPProbe("secret")(context.Background(), srv.URL)
	require.NoError(t, err)
	assert.Equal(t, "node7", id)

	_, err = p2p.NewHTTPProbe("wrong")(context.Background(), srv.URL)
	assert.Error(t, err)
}
