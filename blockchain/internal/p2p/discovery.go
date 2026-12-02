// Package p2p implements Bitcoin-style peer discovery for nodes:
// peers file (peers.dat) -> DNS seeds -> hardcoded seed nodes, then peer exchange (getaddr).
package p2p

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DNSSeedTimeout mirrors Bitcoin Core's 60s wait for DNS seeds before falling back to seed nodes.
const DNSSeedTimeout = 60 * time.Second

// LookupTXTFunc resolves DNS TXT records (net.DefaultResolver.LookupTXT in production).
type LookupTXTFunc func(ctx context.Context, name string) ([]string, error)

// Sources lists every bootstrap source in Bitcoin's priority order.
type Sources struct {
	PeersFile string            // persisted address book, like peers.dat
	DNSSeeds  []string          // domains run by member institutions; TXT records "id=url"
	SeedNodes map[string]string // shipped in genesis.json, last resort
	LookupTXT LookupTXTFunc
	Logger    *slog.Logger
}

// Bootstrap returns the first non-empty peer set from: peers file, DNS seeds, seed nodes.
func Bootstrap(ctx context.Context, src Sources) map[string]string {
	if src.Logger == nil {
		src.Logger = slog.Default()
	}
	if peers, err := LoadPeersFile(src.PeersFile); err != nil {
		src.Logger.Warn("p2p: cannot read peers file", slog.String("path", src.PeersFile), slog.Any("error", err))
	} else if len(peers) > 0 {
		src.Logger.Info("p2p: bootstrapped from peers file", slog.Int("peers", len(peers)))
		return peers
	}

	if len(src.DNSSeeds) > 0 {
		lookup := src.LookupTXT
		if lookup == nil {
			lookup = net.DefaultResolver.LookupTXT
		}
		dnsCtx, cancel := context.WithTimeout(ctx, DNSSeedTimeout)
		peers := QueryDNSSeeds(dnsCtx, src.DNSSeeds, lookup, src.Logger)
		cancel()
		if len(peers) > 0 {
			src.Logger.Info("p2p: bootstrapped from DNS seeds", slog.Int("peers", len(peers)))
			return peers
		}
	}

	peers := map[string]string{}
	for id, u := range src.SeedNodes {
		if u, err := NormalizeURL(u); err == nil && id != "" {
			peers[id] = u
		}
	}
	if len(peers) > 0 {
		src.Logger.Info("p2p: bootstrapped from genesis seed nodes", slog.Int("peers", len(peers)))
	}
	return peers
}

// QueryDNSSeeds reads "id=url" TXT records from each seed domain. Bitcoin seeds return A records
// with an implied port; nodes here are HTTP endpoints, so the TXT record carries id and full URL.
func QueryDNSSeeds(ctx context.Context, seeds []string, lookup LookupTXTFunc, logger *slog.Logger) map[string]string {
	peers := map[string]string{}
	for _, seed := range seeds {
		records, err := lookup(ctx, seed)
		if err != nil {
			logger.Warn("p2p: DNS seed lookup failed", slog.String("seed", seed), slog.Any("error", err))
			continue
		}
		for _, rec := range records {
			for entry := range strings.FieldsSeq(rec) {
				id, u, err := ParseEntry(entry)
				if err != nil {
					logger.Warn("p2p: ignoring bad DNS seed record", slog.String("seed", seed), slog.String("record", entry))
					continue
				}
				if _, exists := peers[id]; !exists {
					peers[id] = u
				}
			}
		}
	}
	return peers
}

// ParseEntry parses and validates one "id=url" peer entry.
func ParseEntry(entry string) (string, string, error) {
	id, raw, ok := strings.Cut(strings.TrimSpace(entry), "=")
	id = strings.TrimSpace(id)
	if !ok || id == "" {
		return "", "", fmt.Errorf("invalid peer entry %q: expected id=url", entry)
	}
	u, err := NormalizeURL(raw)
	if err != nil {
		return "", "", err
	}
	return id, u, nil
}

// NormalizeURL accepts only absolute http(s) URLs (trust boundary for gossiped/DNS addresses).
func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("invalid peer URL %q: must be http(s)://host[:port]", raw)
	}
	return raw, nil
}

// LoadPeersFile reads the persisted address book; a missing file or empty path is an empty book.
func LoadPeersFile(path string) (map[string]string, error) {
	peers := map[string]string{}
	if path == "" {
		return peers, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return peers, nil
	}
	if err != nil {
		return nil, err
	}
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse peers file: %w", err)
	}
	for id, u := range raw {
		if u, err := NormalizeURL(u); err == nil && id != "" {
			peers[id] = u
		}
	}
	return peers, nil
}

// SavePeersFile atomically writes the address book (write temp + rename, so a crash never truncates it).
func SavePeersFile(path string, peers map[string]string) error {
	if path == "" {
		return nil
	}
	data, err := json.MarshalIndent(peers, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
