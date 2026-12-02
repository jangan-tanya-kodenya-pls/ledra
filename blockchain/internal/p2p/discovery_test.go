package p2p_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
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
