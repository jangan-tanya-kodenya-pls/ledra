package config

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// SeedUser defines an initial development user parsed from SEED_USERS.
type SeedUser struct {
	Username string
	Password string
	Role     string
}

// NodeConfig holds runtime configuration for a blockchain validator node.
type NodeConfig struct {
	LogLevel         string `env:"LOG_LEVEL" envDefault:"info"`
	HTTPAddr         string `env:"HTTP_ADDR" envDefault:":9000"`
	DatabaseURL      string `env:"DATABASE_URL"`
	BlocksDir        string `env:"BLOCKS_DIR"` // when set, blocks go to nc*.dat flat files instead of Postgres
	AutoMigrate      bool   `env:"AUTO_MIGRATE" envDefault:"true"`
	ChainID          string `env:"CHAIN_ID,required"`
	GenesisFile      string `env:"GENESIS_FILE,required"`
	NodeID           string `env:"NODE_ID,required"`
	NodePrivateKey   string `env:"NODE_PRIVATE_KEY"` // required only for genesis validators; empty = observer full node
	NodeAPIKey       string `env:"NODE_API_KEY,required"`
	BlockIntervalMs  int    `env:"BLOCK_INTERVAL_MS" envDefault:"1000"`
	MaxTxPerBlock    int    `env:"MAX_TX_PER_BLOCK" envDefault:"200"`
	ProposeTimeoutMs int    `env:"PROPOSE_TIMEOUT_MS" envDefault:"2000"`
	SyncIntervalMs   int    `env:"SYNC_INTERVAL_MS" envDefault:"3000"`
	RoundTimeoutMs   int    `env:"ROUND_TIMEOUT_MS" envDefault:"3000"` // proposer slot length per validator
	LockFile         string `env:"LOCK_FILE"`                          // defaults to BLOCKS_DIR/consensus-lock.json

	// Peer discovery: DNS seeds only (dnsseed/), asked again every DISCOVERY_INTERVAL_MS. A records carry
	// IPs, so each IP is probed on DNS_SEED_PORTS for its node id. DNS_SEEDS=none turns discovery off
	// (single-node dev). Keep the default in step with p2p.DefaultDNSSeed.
	DNSSeeds            []string `env:"DNS_SEEDS" envSeparator:"," envDefault:"dnsseed.ledra.web.id"`
	DNSResolver         string   `env:"DNS_RESOLVER"`                                      // host:port of the seed's DNS server, e.g. 127.0.0.1:5353; empty = system resolver
	DNSSeedPorts        []string `env:"DNS_SEED_PORTS" envSeparator:"," envDefault:"9000"` // HTTP ports tried on each A-record IP
	P2PPublic           bool     `env:"P2P_PUBLIC" envDefault:"false"`
	DiscoveryIntervalMs int      `env:"DISCOVERY_INTERVAL_MS" envDefault:"30000"`
	Peers               []string `env:"PEERS" envSeparator:","` // optional static/bootstrap peers ("id=url"), merged with DNS_SEEDS
}

// APIConfig holds runtime configuration for the REST API gateway.
type APIConfig struct {
	LogLevel           string        `env:"LOG_LEVEL" envDefault:"info"`
	HTTPAddr           string        `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL        string        `env:"DATABASE_URL,required"`
	AutoMigrate        bool          `env:"AUTO_MIGRATE" envDefault:"true"`
	ChainID            string        `env:"CHAIN_ID,required"`
	NodeAPIKey         string        `env:"NODE_API_KEY,required"`
	NodeURLs           []string      `env:"NODE_URLS,required" envSeparator:","`
	SignerID           string        `env:"SIGNER_ID" envDefault:"api-gateway"`
	SignerPrivateKey   string        `env:"SIGNER_PRIVATE_KEY,required"`
	JWTSecret          string        `env:"JWT_SECRET,required"`
	JWTTTL             time.Duration `env:"JWT_TTL" envDefault:"8h"`
	SeedUsers          string        `env:"SEED_USERS"`
	UploadDir          string        `env:"UPLOAD_DIR" envDefault:"/data/uploads"`
	MaxUploadMB        int64         `env:"MAX_UPLOAD_MB" envDefault:"10"`
	PublicBaseURL      string        `env:"PUBLIC_BASE_URL" envDefault:"http://localhost:8080"`
	CitizenRatePerMin  int           `env:"CITIZEN_RATE_PER_MIN" envDefault:"5"`
	TxWaitTimeoutMs    int           `env:"TX_WAIT_TIMEOUT_MS" envDefault:"10000"`
	CORSAllowedOrigins []string      `env:"CORS_ALLOWED_ORIGINS" envSeparator:"," envDefault:"http://localhost:3000"`
}

// WorkerConfig holds runtime configuration for the payment orchestrator worker.
type WorkerConfig struct {
	LogLevel            string   `env:"LOG_LEVEL" envDefault:"info"`
	HTTPAddr            string   `env:"HTTP_ADDR" envDefault:":8081"`
	ChainID             string   `env:"CHAIN_ID,required"`
	NodeAPIKey          string   `env:"NODE_API_KEY,required"`
	NodeURLs            []string `env:"NODE_URLS,required" envSeparator:","`
	SignerID            string   `env:"SIGNER_ID" envDefault:"payment-orchestrator"`
	SignerPrivateKey    string   `env:"SIGNER_PRIVATE_KEY,required"`
	BankBaseURL         string   `env:"BANK_BASE_URL,required"`
	BankAPIKey          string   `env:"BANK_API_KEY,required"`
	BankTimeoutMs       int      `env:"BANK_TIMEOUT_MS" envDefault:"3000"`
	BankMaxRetries      int      `env:"BANK_MAX_RETRIES" envDefault:"3"`
	BankRetryBaseMs     int      `env:"BANK_RETRY_BASE_MS" envDefault:"300"`
	PollIntervalMs      int      `env:"POLL_INTERVAL_MS" envDefault:"1000"`
	ReconcileIntervalMs int      `env:"RECONCILE_INTERVAL_MS" envDefault:"3000"`
}

// MockBankConfig holds runtime configuration for the mock bank sandbox server.
type MockBankConfig struct {
	LogLevel       string `env:"LOG_LEVEL" envDefault:"info"`
	HTTPAddr       string `env:"HTTP_ADDR" envDefault:":8090"`
	BankAPIKey     string `env:"BANK_API_KEY,required"`
	PendingDelayMs int    `env:"PENDING_DELAY_MS" envDefault:"5000"`
	TimeoutDelayMs int    `env:"TIMEOUT_DELAY_MS" envDefault:"5000"`
}

// LoadNodeConfig parses and validates NodeConfig from environment variables.
func LoadNodeConfig() (NodeConfig, error) {
	cfg, err := env.ParseAs[NodeConfig]()
	if err != nil {
		return NodeConfig{}, fmt.Errorf("parse node config: %w", err)
	}
	if cfg.LockFile == "" && cfg.BlocksDir != "" {
		cfg.LockFile = filepath.Join(cfg.BlocksDir, "consensus-lock.json")
	}
	if slices.Contains(cfg.DNSSeeds, "none") { // an empty DNS_SEEDS cannot disable the default, so "none" does
		cfg.DNSSeeds = nil
	}
	if err := cfg.Validate(); err != nil {
		return NodeConfig{}, fmt.Errorf("validate node config: %w", err)
	}
	return cfg, nil
}

// Validate checks domain constraints on NodeConfig.
func (c NodeConfig) Validate() error {
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return errors.New("HTTP_ADDR must not be empty")
	}
	if c.BlocksDir == "" && c.DatabaseURL == "" {
		return errors.New("one of BLOCKS_DIR or DATABASE_URL must be set")
	}
	if c.BlockIntervalMs <= 0 {
		return errors.New("BLOCK_INTERVAL_MS must be > 0")
	}
	if c.MaxTxPerBlock <= 0 {
		return errors.New("MAX_TX_PER_BLOCK must be > 0")
	}
	if c.ProposeTimeoutMs <= 0 {
		return errors.New("PROPOSE_TIMEOUT_MS must be > 0")
	}
	if c.SyncIntervalMs <= 0 {
		return errors.New("SYNC_INTERVAL_MS must be > 0")
	}
	if c.RoundTimeoutMs < 0 {
		return errors.New("ROUND_TIMEOUT_MS must be >= 0")
	}
	if _, err := c.ParsePeers(); err != nil {
		return err
	}
	return nil
}

// ParsePeers parses PEERS ("id=url,...") entries into a map of node ID to normalized base URL.
func (c NodeConfig) ParsePeers() (map[string]string, error) {
	out := make(map[string]string, len(c.Peers))
	for _, entry := range c.Peers {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		id, rawURL, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("invalid PEERS entry %q: expected id=url", entry)
		}
		id = strings.TrimSpace(id)
		rawURL = strings.TrimRight(strings.TrimSpace(rawURL), "/")
		if id == "" || rawURL == "" {
			return nil, fmt.Errorf("invalid PEERS entry %q: id and url must not be empty", entry)
		}
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("invalid PEERS url %q for %q: must be an http(s) URL", rawURL, id)
		}
		out[id] = rawURL
	}
	return out, nil
}

// LoadAPIConfig parses and validates APIConfig from environment variables.
func LoadAPIConfig() (APIConfig, error) {
	cfg, err := env.ParseAs[APIConfig]()
	if err != nil {
		return APIConfig{}, fmt.Errorf("parse api config: %w", err)
	}
	cfg.NodeURLs = sanitizeURLs(cfg.NodeURLs)
	cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")
	cfg.CORSAllowedOrigins = sanitizeURLs(cfg.CORSAllowedOrigins)
	if err := cfg.Validate(); err != nil {
		return APIConfig{}, fmt.Errorf("validate api config: %w", err)
	}
	return cfg, nil
}

// Validate checks domain constraints on APIConfig.
func (c APIConfig) Validate() error {
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return errors.New("HTTP_ADDR must not be empty")
	}
	if len(c.NodeURLs) == 0 {
		return errors.New("NODE_URLS must contain at least one URL")
	}
	if strings.TrimSpace(c.SignerID) == "" {
		return errors.New("SIGNER_ID must not be empty")
	}
	if len(c.JWTSecret) < 32 {
		return errors.New("JWT_SECRET must be at least 32 characters")
	}
	if c.JWTTTL <= 0 {
		return errors.New("JWT_TTL must be > 0")
	}
	if c.MaxUploadMB <= 0 {
		return errors.New("MAX_UPLOAD_MB must be > 0")
	}
	if c.CitizenRatePerMin <= 0 {
		return errors.New("CITIZEN_RATE_PER_MIN must be > 0")
	}
	if c.TxWaitTimeoutMs <= 0 {
		return errors.New("TX_WAIT_TIMEOUT_MS must be > 0")
	}
	if _, err := c.ParseSeedUsers(); err != nil {
		return err
	}
	return nil
}

// ParseSeedUsers parses SEED_USERS (username:password:ROLE,...) entries.
func (c APIConfig) ParseSeedUsers() ([]SeedUser, error) {
	users := []SeedUser{}
	if strings.TrimSpace(c.SeedUsers) == "" {
		return users, nil
	}

	for _, entry := range strings.Split(c.SeedUsers, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ":")
		if len(parts) != 3 {
			return nil, fmt.Errorf("invalid SEED_USERS entry: expected username:password:ROLE")
		}
		username := strings.TrimSpace(parts[0])
		password := parts[1]
		role := strings.ToUpper(strings.TrimSpace(parts[2]))
		if username == "" || password == "" {
			return nil, errors.New("SEED_USERS username and password must not be empty")
		}
		if role != "ADMIN" && role != "AUDITOR" {
			return nil, fmt.Errorf("invalid SEED_USERS role %q: must be ADMIN or AUDITOR", role)
		}
		users = append(users, SeedUser{
			Username: username,
			Password: password,
			Role:     role,
		})
	}

	return users, nil
}

// LoadWorkerConfig parses and validates WorkerConfig from environment variables.
func LoadWorkerConfig() (WorkerConfig, error) {
	cfg, err := env.ParseAs[WorkerConfig]()
	if err != nil {
		return WorkerConfig{}, fmt.Errorf("parse worker config: %w", err)
	}
	cfg.NodeURLs = sanitizeURLs(cfg.NodeURLs)
	cfg.BankBaseURL = strings.TrimRight(strings.TrimSpace(cfg.BankBaseURL), "/")
	if err := cfg.Validate(); err != nil {
		return WorkerConfig{}, fmt.Errorf("validate worker config: %w", err)
	}
	return cfg, nil
}

// Validate checks domain constraints on WorkerConfig.
func (c WorkerConfig) Validate() error {
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return errors.New("HTTP_ADDR must not be empty")
	}
	if len(c.NodeURLs) == 0 {
		return errors.New("NODE_URLS must contain at least one URL")
	}
	if strings.TrimSpace(c.SignerID) == "" {
		return errors.New("SIGNER_ID must not be empty")
	}
	if c.BankTimeoutMs <= 0 {
		return errors.New("BANK_TIMEOUT_MS must be > 0")
	}
	if c.BankMaxRetries < 0 {
		return errors.New("BANK_MAX_RETRIES must be >= 0")
	}
	if c.BankRetryBaseMs <= 0 {
		return errors.New("BANK_RETRY_BASE_MS must be > 0")
	}
	if c.PollIntervalMs <= 0 {
		return errors.New("POLL_INTERVAL_MS must be > 0")
	}
	if c.ReconcileIntervalMs <= 0 {
		return errors.New("RECONCILE_INTERVAL_MS must be > 0")
	}
	return nil
}

// LoadMockBankConfig parses and validates MockBankConfig from environment variables.
func LoadMockBankConfig() (MockBankConfig, error) {
	cfg, err := env.ParseAs[MockBankConfig]()
	if err != nil {
		return MockBankConfig{}, fmt.Errorf("parse mockbank config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return MockBankConfig{}, fmt.Errorf("validate mockbank config: %w", err)
	}
	return cfg, nil
}

// Validate checks domain constraints on MockBankConfig.
func (c MockBankConfig) Validate() error {
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return errors.New("HTTP_ADDR must not be empty")
	}
	if c.PendingDelayMs < 0 {
		return errors.New("PENDING_DELAY_MS must be >= 0")
	}
	if c.TimeoutDelayMs < 0 {
		return errors.New("TIMEOUT_DELAY_MS must be >= 0")
	}
	return nil
}

func sanitizeURLs(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, u := range raw {
		trimmed := strings.TrimRight(strings.TrimSpace(u), "/")
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
