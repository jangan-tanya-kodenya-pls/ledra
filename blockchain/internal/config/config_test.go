package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/config"
)

func TestLoadNodeConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://chain:chain@postgres:5432/node1?sslmode=disable")
	t.Setenv("CHAIN_ID", "golang-blockchain-dev")
	t.Setenv("GENESIS_FILE", "/app/deployments/genesis.json")
	t.Setenv("NODE_ID", "node1")
	t.Setenv("NODE_PRIVATE_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("NODE_API_KEY", "dev-node-key")

	cfg, err := config.LoadNodeConfig()
	require.NoError(t, err)
	assert.Equal(t, ":9000", cfg.HTTPAddr)
	assert.Equal(t, 1000, cfg.BlockIntervalMs)
	assert.Equal(t, 200, cfg.MaxTxPerBlock)
	assert.True(t, cfg.AutoMigrate)
}

func TestLoadNodeConfigMissingRequired(t *testing.T) {
	_, err := config.LoadNodeConfig()
	require.Error(t, err)
}

func TestLoadAPIConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://chain:chain@postgres:5432/api?sslmode=disable")
	t.Setenv("CHAIN_ID", "golang-blockchain-dev")
	t.Setenv("NODE_API_KEY", "dev-node-key")
	t.Setenv("NODE_URLS", "http://node1:9000/, http://node2:9000")
	t.Setenv("SIGNER_PRIVATE_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("JWT_SECRET", "dev-only-jwt-secret-change-me-0123456789")
	t.Setenv("SEED_USERS", "admin:admin123:ADMIN,auditor:auditor123:AUDITOR")

	cfg, err := config.LoadAPIConfig()
	require.NoError(t, err)
	assert.Equal(t, ":8080", cfg.HTTPAddr)
	assert.Equal(t, 8*time.Hour, cfg.JWTTTL)
	assert.Equal(t, []string{"http://node1:9000", "http://node2:9000"}, cfg.NodeURLs)
	assert.Equal(t, []string{"http://localhost:3000"}, cfg.CORSAllowedOrigins)

	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:3000/, https://app.example.com/")
	cfgCustom, err := config.LoadAPIConfig()
	require.NoError(t, err)
	assert.Equal(t, []string{"http://localhost:3000", "https://app.example.com"}, cfgCustom.CORSAllowedOrigins)

	users, err := cfg.ParseSeedUsers()
	require.NoError(t, err)
	require.Len(t, users, 2)
	assert.Equal(t, "admin", users[0].Username)
	assert.Equal(t, "ADMIN", users[0].Role)
	assert.Equal(t, "auditor", users[1].Username)
	assert.Equal(t, "AUDITOR", users[1].Role)
}

func TestLoadAPIConfigShortJWTSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://chain:chain@postgres:5432/api?sslmode=disable")
	t.Setenv("CHAIN_ID", "golang-blockchain-dev")
	t.Setenv("NODE_API_KEY", "dev-node-key")
	t.Setenv("NODE_URLS", "http://node1:9000")
	t.Setenv("SIGNER_PRIVATE_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("JWT_SECRET", "too-short")

	_, err := config.LoadAPIConfig()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "JWT_SECRET")
}

func TestLoadWorkerConfig(t *testing.T) {
	t.Setenv("CHAIN_ID", "golang-blockchain-dev")
	t.Setenv("NODE_API_KEY", "dev-node-key")
	t.Setenv("NODE_URLS", "http://node1:9000")
	t.Setenv("SIGNER_PRIVATE_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("BANK_BASE_URL", "http://mockbank:8090/")
	t.Setenv("BANK_API_KEY", "dev-bank-key")

	cfg, err := config.LoadWorkerConfig()
	require.NoError(t, err)
	assert.Equal(t, ":8081", cfg.HTTPAddr)
	assert.Equal(t, "http://mockbank:8090", cfg.BankBaseURL)
	assert.Equal(t, 3, cfg.BankMaxRetries)
}

func TestLoadMockBankConfig(t *testing.T) {
	t.Setenv("BANK_API_KEY", "dev-bank-key")

	cfg, err := config.LoadMockBankConfig()
	require.NoError(t, err)
	assert.Equal(t, ":8090", cfg.HTTPAddr)
	assert.Equal(t, 5000, cfg.PendingDelayMs)
	assert.Equal(t, 5000, cfg.TimeoutDelayMs)
}

func TestNodeConfigRequiresBlockStorage(t *testing.T) {
	cfg := config.NodeConfig{HTTPAddr: ":9000", BlockIntervalMs: 1, MaxTxPerBlock: 1, ProposeTimeoutMs: 1, SyncIntervalMs: 1}
	require.ErrorContains(t, cfg.Validate(), "BLOCKS_DIR or DATABASE_URL")

	cfg.BlocksDir = "/data/blocks"
	require.NoError(t, cfg.Validate())
}

func TestNodeConfigDNSSeedDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("CHAIN_ID", "c")
	t.Setenv("GENESIS_FILE", "g.json")
	t.Setenv("NODE_ID", "n")
	t.Setenv("NODE_API_KEY", "k")

	cfg, err := config.LoadNodeConfig()
	require.NoError(t, err)
	assert.Equal(t, []string{"dnsseed.ledra.web.id"}, cfg.DNSSeeds)
	assert.Equal(t, []string{"9000"}, cfg.DNSSeedPorts)
	assert.Empty(t, cfg.DNSResolver)

	// An empty value falls back to the default, so DNS seeding is switched off with "none".
	t.Setenv("DNS_SEEDS", "none")
	t.Setenv("DNS_RESOLVER", "127.0.0.1:5353")
	t.Setenv("DNS_SEED_PORTS", "9001,9002")
	cfg, err = config.LoadNodeConfig()
	require.NoError(t, err)
	assert.Empty(t, cfg.DNSSeeds)
	assert.Equal(t, "127.0.0.1:5353", cfg.DNSResolver)
	assert.Equal(t, []string{"9001", "9002"}, cfg.DNSSeedPorts)
}

func TestNodeConfigParsePeers(t *testing.T) {
	t.Setenv("BLOCKS_DIR", "/data/blocks")
	t.Setenv("CHAIN_ID", "c")
	t.Setenv("GENESIS_FILE", "g.json")
	t.Setenv("NODE_ID", "node1")
	t.Setenv("NODE_API_KEY", "k")
	t.Setenv("PEERS", "node1=http://node1:9000/, node2 = http://node2:9000/ , ")

	cfg, err := config.LoadNodeConfig()
	require.NoError(t, err)
	peers, err := cfg.ParsePeers()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"node1": "http://node1:9000",
		"node2": "http://node2:9000",
	}, peers)

	t.Setenv("PEERS", "missing-equals")
	_, err = config.LoadNodeConfig()
	require.Error(t, err)

	t.Setenv("PEERS", "node2=ftp://node2:9000")
	_, err = config.LoadNodeConfig()
	require.Error(t, err)
}
