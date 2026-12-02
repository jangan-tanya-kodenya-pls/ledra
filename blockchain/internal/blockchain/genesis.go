package blockchain

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// GenesisPrevHash is 64 zeroes used as PrevHash for block height 0.
var GenesisPrevHash = strings.Repeat("0", 64)

// Bitcoin-style genesis block constants (2026-11-25 00:17:00 WIB / 2026-11-24T17:17:00Z).
const (
	GenesisChainID     = "golang-blockchain-dev"
	GenesisTimeMs      = int64(1795540620000)
	GenesisHex         = "4d4b52492031362f30372f32303235204b504b3a204b6572756769616e204e6567617261204d656e696e676b6174205369676e6966696b616e205469617020546168756e20416b69626174204b6f7275707369"
	GenesisNonce       = "genesis-0"
	GenesisTxHash      = "3c13d750634c5c5d34392f035be2d383be47f1e56c023e601ec8b491bc71a826"
	GenesisTxRoot      = "15959f3ac0a086e5e5aec857ba8f0b711e1187ea9a1b93e790a91db4c4a7b8ec"
	GenesisReceiptRoot = "39c8b59e698ec22b6b67987b3062d3cae8859f3348624f13c3f04a7787f464cc"
	GenesisHash        = "d84391cdad64a1ac2cdc866d1e77630223e5062704dd35a0c71cea9cf559fc1d"
)

// GenesisCoinbasePayload is the canonical JSON payload embedded inside the genesis block transaction.
type GenesisCoinbasePayload struct {
	Coinbase string `json:"coinbase"`
}

// GenesisBlock returns the immutable  Bitcoin-style genesis block at height 0.
func GenesisBlock() Block {
	payload, err := json.Marshal(GenesisCoinbasePayload{Coinbase: GenesisHex})
	if err != nil {
		panic("marshal  genesis payload: " + err.Error())
	}

	genesisTx := Transaction{
		Hash:        GenesisTxHash,
		ChainID:     GenesisChainID,
		Type:        TxGenesis,
		Signer:      "genesis",
		Actor:       "genesis",
		ActorRole:   RoleSystem,
		Nonce:       GenesisNonce,
		TimestampMs: GenesisTimeMs,
		Payload:     payload,
		Signature:   "",
	}
	genesisReceipt := Receipt{
		TxHash: GenesisTxHash,
		Status: ReceiptAccepted,
		Codes:  []string{},
	}

	block := Block{
		ChainID:      GenesisChainID,
		Height:       0,
		PrevHash:     GenesisPrevHash,
		TimestampMs:  GenesisTimeMs,
		TxRoot:       GenesisTxRoot,
		ReceiptRoot:  GenesisReceiptRoot,
		Proposer:     "genesis",
		Hash:         GenesisHash,
		Transactions: []Transaction{genesisTx},
		Receipts:     []Receipt{genesisReceipt},
		Signatures:   []Vote{},
	}

	// Self-verify  hashes just like Bitcoin's genesis block assertions.
	if HashTransaction(genesisTx) != GenesisTxHash {
		panic(" genesis tx hash mismatch")
	}
	if txRoot, err := ComputeTxRoot(block.Transactions); err != nil || txRoot != GenesisTxRoot {
		panic(" genesis tx root mismatch")
	}
	if receiptRoot, err := ComputeReceiptRoot(block.Receipts); err != nil || receiptRoot != GenesisReceiptRoot {
		panic(" genesis receipt root mismatch")
	}
	if HashBlockHeader(block) != GenesisHash {
		panic(" genesis block hash mismatch")
	}

	return block
}

// ValidatorGenesis describes a validator registered in genesis.json.
type ValidatorGenesis struct {
	ID        string `json:"id"`
	PublicKey string `json:"public_key"`
}

// SignerGenesis describes a non-validator transaction signer registered in genesis.json.
type SignerGenesis struct {
	ID             string   `json:"id"`
	PublicKey      string   `json:"public_key"`
	AllowedTxTypes []string `json:"allowed_tx_types"`
}

// Genesis defines the chain identity, validators, and permitted transaction signers (Section 8.1).
type Genesis struct {
	ChainID       string             `json:"chain_id"`
	GenesisTimeMs int64              `json:"genesis_time_ms"`
	Validators    []ValidatorGenesis `json:"validators"`
	Signers       []SignerGenesis    `json:"signers"`
	// SeedNodes is the last-resort bootstrap list (id -> base URL) shipped with the release, like Bitcoin Core's hardcoded seeds.
	SeedNodes map[string]string `json:"seed_nodes,omitempty"`

	validatorKeys map[string]ed25519.PublicKey
	signerKeys    map[string]ed25519.PublicKey
	signerAllowed map[string]map[string]struct{}
}

// LoadGenesis reads, parses, and validates a genesis JSON file.
func LoadGenesis(path string) (*Genesis, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read genesis file %q: %w", path, err)
	}
	return ParseGenesis(data)
}

// ParseGenesis unmarshals and validates raw genesis JSON bytes.
func ParseGenesis(data []byte) (*Genesis, error) {
	var g Genesis
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("unmarshal genesis: %w", err)
	}
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return &g, nil
}

// Validate checks genesis invariants and populates internal lookup indexes.
func (g *Genesis) Validate() error {
	if strings.TrimSpace(g.ChainID) == "" {
		return errors.New("genesis chain_id must not be empty")
	}
	if g.GenesisTimeMs <= 0 {
		return errors.New("genesis_time_ms must be > 0")
	}
	if len(g.Validators) == 0 {
		return errors.New("genesis must define at least one validator")
	}

	g.validatorKeys = make(map[string]ed25519.PublicKey, len(g.Validators))
	for _, v := range g.Validators {
		if strings.TrimSpace(v.ID) == "" {
			return errors.New("validator id must not be empty")
		}
		if _, exists := g.validatorKeys[v.ID]; exists {
			return fmt.Errorf("duplicate validator id %q", v.ID)
		}
		pub, err := DecodePublicKey(v.PublicKey)
		if err != nil {
			return fmt.Errorf("validator %q public key: %w", v.ID, err)
		}
		g.validatorKeys[v.ID] = pub
	}

	g.signerKeys = make(map[string]ed25519.PublicKey, len(g.Signers))
	g.signerAllowed = make(map[string]map[string]struct{}, len(g.Signers))
	for _, s := range g.Signers {
		if strings.TrimSpace(s.ID) == "" {
			return errors.New("signer id must not be empty")
		}
		if _, exists := g.signerKeys[s.ID]; exists {
			return fmt.Errorf("duplicate signer id %q", s.ID)
		}
		pub, err := DecodePublicKey(s.PublicKey)
		if err != nil {
			return fmt.Errorf("signer %q public key: %w", s.ID, err)
		}
		g.signerKeys[s.ID] = pub
		allowed := make(map[string]struct{}, len(s.AllowedTxTypes))
		for _, txType := range s.AllowedTxTypes {
			allowed[txType] = struct{}{}
		}
		g.signerAllowed[s.ID] = allowed
	}

	return nil
}

// Quorum returns the majority validator count: floor(N/2) + 1.
func (g *Genesis) Quorum() int {
	return len(g.Validators)/2 + 1
}

// ValidatorPubKey returns the Ed25519 public key for validatorID.
func (g *Genesis) ValidatorPubKey(validatorID string) (ed25519.PublicKey, bool) {
	if g.validatorKeys == nil {
		return nil, false
	}
	pub, ok := g.validatorKeys[validatorID]
	return pub, ok
}

// SignerPubKey returns the Ed25519 public key for signerID.
func (g *Genesis) SignerPubKey(signerID string) (ed25519.PublicKey, bool) {
	if g.signerKeys == nil {
		return nil, false
	}
	pub, ok := g.signerKeys[signerID]
	return pub, ok
}

// IsTxTypeAllowed reports whether signerID is permitted to sign txType.
func (g *Genesis) IsTxTypeAllowed(signerID, txType string) bool {
	if g.signerAllowed == nil {
		return false
	}
	allowed, ok := g.signerAllowed[signerID]
	if !ok {
		return false
	}
	_, ok = allowed[txType]
	return ok
}

// BuildGenesisBlock returns the  genesis block for the default chain, or computes one
// deterministically with the embedded genesis message when custom chain_id/genesis_time_ms are configured.
func (g *Genesis) BuildGenesisBlock() (Block, error) {
	if err := g.Validate(); err != nil {
		return Block{}, err
	}

	if g.ChainID == GenesisChainID && g.GenesisTimeMs == GenesisTimeMs {
		return GenesisBlock(), nil
	}

	payload, err := json.Marshal(GenesisCoinbasePayload{Coinbase: GenesisHex})
	if err != nil {
		return Block{}, fmt.Errorf("marshal genesis payload: %w", err)
	}

	genesisTx := Transaction{
		ChainID:     g.ChainID,
		Type:        TxGenesis,
		Signer:      "genesis",
		Actor:       "genesis",
		ActorRole:   RoleSystem,
		Nonce:       GenesisNonce,
		TimestampMs: g.GenesisTimeMs,
		Payload:     payload,
	}

	genesisTx.Hash = HashTransaction(genesisTx)

	txs := []Transaction{genesisTx}
	receipts := []Receipt{
		{
			TxHash: genesisTx.Hash,
			Status: ReceiptAccepted,
			Codes:  []string{},
		},
	}

	txRoot, err := ComputeTxRoot(txs)
	if err != nil {
		return Block{}, fmt.Errorf("compute genesis tx root: %w", err)
	}
	receiptRoot, err := ComputeReceiptRoot(receipts)
	if err != nil {
		return Block{}, fmt.Errorf("compute genesis receipt root: %w", err)
	}

	block := Block{
		ChainID:      g.ChainID,
		Height:       0,
		PrevHash:     GenesisPrevHash,
		TimestampMs:  g.GenesisTimeMs,
		TxRoot:       txRoot,
		ReceiptRoot:  receiptRoot,
		Proposer:     "genesis",
		Transactions: txs,
		Receipts:     receipts,
		Signatures:   []Vote{},
	}
	block.Hash = HashBlockHeader(block)
	return block, nil
}
