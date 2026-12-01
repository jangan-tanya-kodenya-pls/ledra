package memstore_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/storage/memstore"
)

func TestMemStoreAppendHeadGetRange(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := memstore.New()

	_, exists, err := store.Head(ctx)
	require.NoError(t, err)
	assert.False(t, exists)

	_, err = store.GetByHeight(ctx, 0)
	require.Error(t, err)
	assert.True(t, errors.Is(err, blockchain.ErrBlockNotFound))

	// Height 1 before height 0 must fail.
	err = store.Append(ctx, blockchain.Block{Height: 1})
	require.Error(t, err)
	assert.True(t, errors.Is(err, blockchain.ErrInvalidHeight))

	payload, err := json.Marshal(struct {
		Title string `json:"title"`
	}{Title: "Jembatan & Drainase <Desa> — Unicode ✓"})
	require.NoError(t, err)

	b0 := blockchain.Block{
		ChainID:      "test",
		Height:       0,
		PrevHash:     blockchain.GenesisPrevHash,
		TimestampMs:  1000,
		Transactions: []blockchain.Transaction{},
		Receipts:     []blockchain.Receipt{},
		Signatures:   []blockchain.Vote{},
	}
	b0.Hash = blockchain.HashBlockHeader(b0)
	require.NoError(t, store.Append(ctx, b0))

	b1 := blockchain.Block{
		ChainID:     "test",
		Height:      1,
		PrevHash:    b0.Hash,
		TimestampMs: 2000,
		Transactions: []blockchain.Transaction{
			{
				Hash:        blockchain.HashBytes(payload),
				ChainID:     "test",
				Type:        blockchain.TxProjectCreated,
				Payload:     payload,
				TimestampMs: 1999,
			},
		},
		Receipts:   []blockchain.Receipt{{TxHash: blockchain.HashBytes(payload), Status: blockchain.ReceiptAccepted, Codes: []string{}}},
		Signatures: []blockchain.Vote{},
	}
	b1.Hash = blockchain.HashBlockHeader(b1)
	require.NoError(t, store.Append(ctx, b1))

	head, exists, err := store.Head(ctx)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, uint64(1), head.Height)
	assert.Equal(t, payload, []byte(head.Transactions[0].Payload))

	got0, err := store.GetByHeight(ctx, 0)
	require.NoError(t, err)
	assert.Equal(t, b0.Hash, got0.Hash)

	rng, err := store.Range(ctx, 0, 10)
	require.NoError(t, err)
	require.Len(t, rng, 2)
	assert.Equal(t, b0.Hash, rng[0].Hash)
	assert.Equal(t, b1.Hash, rng[1].Hash)

	emptyRng, err := store.Range(ctx, 5, 10)
	require.NoError(t, err)
	assert.Empty(t, emptyRng)

	// Canceled context fails cleanly.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	require.Error(t, store.Append(canceled, blockchain.Block{Height: 2}))
}
