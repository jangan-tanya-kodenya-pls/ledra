package blockchain_test

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
)

type goldenFixture struct {
	ChainID string `json:"chain_id"`
	Genesis struct {
		GenesisTimeMs int64  `json:"genesis_time_ms"`
		CoinbaseHex   string `json:"coinbase_hex"`
		TxHash        string `json:"tx_hash"`
		TxRoot        string `json:"tx_root"`
		ReceiptRoot   string `json:"receipt_root"`
		Hash          string `json:"hash"`
	} `json:"genesis"`
	Transaction struct {
		Type         string `json:"type"`
		Signer       string `json:"signer"`
		Actor        string `json:"actor"`
		ActorRole    string `json:"actor_role"`
		Nonce        string `json:"nonce"`
		TimestampMs  int64  `json:"timestamp_ms"`
		PayloadRaw   string `json:"payload_raw"`
		ExpectedHash string `json:"expected_hash"`
	} `json:"transaction"`
	Block struct {
		Height              uint64 `json:"height"`
		TimestampMs         int64  `json:"timestamp_ms"`
		Proposer            string `json:"proposer"`
		ExpectedTxRoot      string `json:"expected_tx_root"`
		ExpectedReceiptRoot string `json:"expected_receipt_root"`
		ExpectedHash        string `json:"expected_hash"`
	} `json:"block"`
}

func TestGoldenHashes(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("testdata/golden.json")
	require.NoError(t, err)

	var fixture goldenFixture
	require.NoError(t, json.Unmarshal(raw, &fixture))

	genesis, err := blockchain.LoadGenesis("../../deployments/genesis.json")
	require.NoError(t, err)

	genesisBlock, err := genesis.BuildGenesisBlock()
	require.NoError(t, err)

	hardcoded := blockchain.GenesisBlock()
	assert.Equal(t, hardcoded, genesisBlock)
	assert.Equal(t, fixture.Genesis.GenesisTimeMs, genesisBlock.TimestampMs)
	require.Len(t, genesisBlock.Transactions, 1)
	assert.Equal(t, fixture.Genesis.TxHash, genesisBlock.Transactions[0].Hash)
	var coinbase blockchain.GenesisCoinbasePayload
	require.NoError(t, json.Unmarshal(genesisBlock.Transactions[0].Payload, &coinbase))
	assert.Equal(t, fixture.Genesis.CoinbaseHex, coinbase.Coinbase)
	assert.NotContains(t, string(genesisBlock.Transactions[0].Payload), "MKRI")
	decodedMsg, err := hex.DecodeString(coinbase.Coinbase)
	require.NoError(t, err)
	assert.Equal(t, "MKRI 16/07/2025 KPK: Kerugian Negara Meningkat Signifikan Tiap Tahun Akibat Korupsi", string(decodedMsg))
	assert.Equal(t, fixture.Genesis.TxRoot, genesisBlock.TxRoot)
	assert.Equal(t, fixture.Genesis.ReceiptRoot, genesisBlock.ReceiptRoot)
	assert.Equal(t, fixture.Genesis.Hash, genesisBlock.Hash)

	type goldenPayload struct {
		ProjectID string `json:"project_id"`
		Note      string `json:"note"`
	}
	marshaledPayload, err := json.Marshal(goldenPayload{
		ProjectID: "prj-golden-1",
		Note:      "Jembatan & Drainase <Desa> — Sukamaju",
	})
	require.NoError(t, err)
	assert.Equal(t, fixture.Transaction.PayloadRaw, string(marshaledPayload))
	assert.True(t, blockchain.IsCanonicalPayload(marshaledPayload))

	_, apiPriv := blockchain.DeterministicKeyPair(fixture.ChainID, "api-gateway")
	tx := blockchain.Transaction{
		ChainID:     fixture.ChainID,
		Type:        fixture.Transaction.Type,
		Signer:      fixture.Transaction.Signer,
		Actor:       fixture.Transaction.Actor,
		ActorRole:   fixture.Transaction.ActorRole,
		Nonce:       fixture.Transaction.Nonce,
		TimestampMs: fixture.Transaction.TimestampMs,
		Payload:     marshaledPayload,
	}
	require.NoError(t, blockchain.SignTransaction(&tx, apiPriv))
	assert.Equal(t, fixture.Transaction.ExpectedHash, tx.Hash)

	receipt := blockchain.Receipt{
		TxHash: tx.Hash,
		Status: blockchain.ReceiptAccepted,
		Codes:  []string{},
	}
	txRoot, err := blockchain.ComputeTxRoot([]blockchain.Transaction{tx})
	require.NoError(t, err)
	receiptRoot, err := blockchain.ComputeReceiptRoot([]blockchain.Receipt{receipt})
	require.NoError(t, err)

	blk := blockchain.Block{
		ChainID:      fixture.ChainID,
		Height:       fixture.Block.Height,
		PrevHash:     genesisBlock.Hash,
		TimestampMs:  fixture.Block.TimestampMs,
		TxRoot:       txRoot,
		ReceiptRoot:  receiptRoot,
		Proposer:     fixture.Block.Proposer,
		Transactions: []blockchain.Transaction{tx},
		Receipts:     []blockchain.Receipt{receipt},
		Signatures:   []blockchain.Vote{},
	}
	blk.Hash = blockchain.HashBlockHeader(blk)

	assert.Equal(t, fixture.Block.ExpectedTxRoot, blk.TxRoot)
	assert.Equal(t, fixture.Block.ExpectedReceiptRoot, blk.ReceiptRoot)
	assert.Equal(t, fixture.Block.ExpectedHash, blk.Hash)

	// Verify JSON roundtrip preserves exact payload bytes and hashes (Invariant #3).
	encoded, err := json.Marshal(blk)
	require.NoError(t, err)
	var decoded blockchain.Block
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	assert.Equal(t, tx.Hash, blockchain.HashTransaction(decoded.Transactions[0]))
	assert.Equal(t, blk.Hash, blockchain.HashBlockHeader(decoded))
}

func TestIsCanonicalPayload(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name:    "compact canonical json",
			payload: `{"a":1,"b":"ok"}`,
			want:    true,
		},
		{
			name:    "escaped html chars canonical",
			payload: `{"note":"a \u0026 b \u003c c \u003e d"}`,
			want:    true,
		},
		{
			name:    "pretty printed json rejected",
			payload: "{\n  \"a\": 1\n}",
			want:    false,
		},
		{
			name:    "unescaped ampersand rejected",
			payload: `{"note":"a & b"}`,
			want:    false,
		},
		{
			name:    "invalid json rejected",
			payload: `{"a":`,
			want:    false,
		},
		{
			name:    "empty rejected",
			payload: "",
			want:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, blockchain.IsCanonicalPayload(json.RawMessage(tc.payload)))
		})
	}
}

func TestDecodeHash(t *testing.T) {
	t.Parallel()

	valid := blockchain.HashBytes([]byte("hello"))
	raw, err := blockchain.DecodeHash(valid)
	require.NoError(t, err)
	assert.Len(t, raw, 32)
	assert.True(t, blockchain.IsValidHash(valid))

	assert.False(t, blockchain.IsValidHash("short"))
	assert.False(t, blockchain.IsValidHash("E3B0C44298FC1C149AFBF4C8996FB92427AE41E4649B934CA495991B7852B855"))
	assert.False(t, blockchain.IsValidHash("zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"))
}
