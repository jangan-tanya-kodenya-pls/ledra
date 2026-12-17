package p2p_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/p2p"
)

func TestDiscoverProbesEveryIPAndPort(t *testing.T) {
	t.Parallel()

	lookup := func(_ context.Context, name string) ([]string, error) {
		if name == "dnsseed.ledra.web.id" {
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

	got := p2p.Discover(context.Background(), p2p.Sources{
		DNSSeeds: []string{"down.example", "dnsseed.ledra.web.id"}, LookupHost: lookup, Probe: probe,
		SeedPorts: []string{"9001", "9002", "9003", "9004"}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	assert.Equal(t, map[string]string{
		"node1": "http://10.0.0.5:9001", "node2": "http://10.0.0.5:9002", "node3": "http://10.0.0.5:9003",
	}, got)

	// A seed that is down yields nothing: the caller retries on its next round.
	got = p2p.Discover(context.Background(), p2p.Sources{
		DNSSeeds: []string{"down.example"}, LookupHost: lookup, Probe: probe, SeedPorts: []string{"9001"},
	})
	assert.Empty(t, got)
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
