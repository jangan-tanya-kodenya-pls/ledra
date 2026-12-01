package filestore_test

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/storage/filestore"
)

func nextBlock(prev blockchain.Block) blockchain.Block {
	b := blockchain.Block{
		ChainID:     prev.ChainID,
		Height:      prev.Height + 1,
		PrevHash:    prev.Hash,
		TimestampMs: prev.TimestampMs + 1000,
	}
	b.Normalize()
	b.Hash = blockchain.HashBlockHeader(b)
	return b
}

func TestFileStoreGenesisRolloverReopen(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()

	// Small max size forces one block per file after genesis.
	store, err := filestore.Open(dir, 512)
	require.NoError(t, err)

	_, exists, err := store.Head(ctx)
	require.NoError(t, err)
	assert.False(t, exists)

	genesis := blockchain.GenesisBlock()
	require.NoError(t, store.Append(ctx, genesis))
	require.ErrorIs(t, store.Append(ctx, genesis), blockchain.ErrInvalidHeight)

	prev := genesis
	for range 3 {
		prev = nextBlock(prev)
		require.NoError(t, store.Append(ctx, prev))
	}

	// nc00000.dat starts with the magic + genesis block.
	raw, err := os.ReadFile(filepath.Join(dir, "nc00000.dat"))
	require.NoError(t, err)
	assert.Equal(t, filestore.Magic[:], raw[:4])
	size := binary.LittleEndian.Uint32(raw[4:8])
	assert.Contains(t, string(raw[8:8+size]), blockchain.GenesisHash)

	for n := range 4 {
		assert.FileExists(t, filepath.Join(dir, filestore.FileName(n)))
	}

	// Reopen rebuilds the index from the .dat files.
	reopened, err := filestore.Open(dir, 512)
	require.NoError(t, err)
	head, exists, err := reopened.Head(ctx)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, prev.Hash, head.Hash)

	got0, err := reopened.GetByHeight(ctx, 0)
	require.NoError(t, err)
	assert.Equal(t, blockchain.GenesisHash, got0.Hash)
	assert.Equal(t, genesis.Transactions[0].Payload, got0.Transactions[0].Payload)

	rng, err := reopened.Range(ctx, 1, 10)
	require.NoError(t, err)
	require.Len(t, rng, 3)
	assert.Equal(t, prev.Hash, rng[2].Hash)

	_, err = reopened.GetByHeight(ctx, 9)
	assert.True(t, errors.Is(err, blockchain.ErrBlockNotFound))

	// Appending continues after reopen.
	require.NoError(t, reopened.Append(ctx, nextBlock(prev)))
}

func TestFileStoreTruncatesTornTail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()

	store, err := filestore.Open(dir, 0)
	require.NoError(t, err)
	genesis := blockchain.GenesisBlock()
	require.NoError(t, store.Append(ctx, genesis))

	// Simulate a crash mid-write: a header with no payload.
	path := filepath.Join(dir, "nc00000.dat")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.Write(append(filestore.Magic[:], 0xff, 0, 0, 0, '{'))
	require.NoError(t, err)
	require.NoError(t, f.Close())

	reopened, err := filestore.Open(dir, 0)
	require.NoError(t, err)
	head, exists, err := reopened.Head(ctx)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, uint64(0), head.Height)
	require.NoError(t, reopened.Append(ctx, nextBlock(genesis)))

	again, err := filestore.Open(dir, 0)
	require.NoError(t, err)
	head, _, err = again.Head(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), head.Height)
}

func TestFileStoreRefusesCorruptionInsteadOfTruncating(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()

	store, err := filestore.Open(dir, 0)
	require.NoError(t, err)
	genesis := blockchain.GenesisBlock()
	require.NoError(t, store.Append(ctx, genesis))
	require.NoError(t, store.Append(ctx, nextBlock(genesis)))

	// Edit the newest record so its JSON no longer decodes (same file length).
	path := filepath.Join(dir, "nc00000.dat")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	raw[len(raw)-1] = 'X'
	require.NoError(t, os.WriteFile(path, raw, 0o644))

	_, err = filestore.Open(dir, 0)
	require.ErrorContains(t, err, "corrupt")

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, raw, after, "corrupt file must be left untouched")
}
