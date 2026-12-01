package blockchain_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
)

func TestMempoolFIFOAndLimits(t *testing.T) {
	t.Parallel()

	mp := blockchain.NewMempool(3)
	mk := func(n int) blockchain.Transaction {
		tx := blockchain.Transaction{
			ChainID: "c",
			Signer:  "api-gateway",
			Nonce:   fmt.Sprintf("nonce-%d", n),
			Payload: []byte(`{"ok":true}`),
		}
		tx.Hash = blockchain.HashTransaction(tx)
		return tx
	}

	tx1, tx2, tx3, tx4 := mk(1), mk(2), mk(3), mk(4)
	require.NoError(t, mp.Add(tx1))
	require.NoError(t, mp.Add(tx2))

	// Duplicate hash rejected.
	err := mp.Add(tx1)
	var coded *blockchain.CodedError
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, blockchain.ErrCodeDuplicateTx, coded.ErrorCode())

	// Duplicate nonce rejected.
	dupNonce := tx1
	dupNonce.Payload = []byte(`{"ok":false}`)
	dupNonce.Hash = blockchain.HashTransaction(dupNonce)
	err = mp.Add(dupNonce)
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, blockchain.ErrCodeDuplicateNonce, coded.ErrorCode())

	require.NoError(t, mp.Add(tx3))

	// Full mempool rejected.
	err = mp.Add(tx4)
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, blockchain.ErrCodeMempoolFull, coded.ErrorCode())

	// FIFO peek.
	peeked := mp.Peek(2)
	require.Len(t, peeked, 2)
	assert.Equal(t, tx1.Hash, peeked[0].Hash)
	assert.Equal(t, tx2.Hash, peeked[1].Hash)
	assert.Equal(t, 3, mp.Len())

	// Remove and verify remaining.
	mp.Remove([]blockchain.Transaction{tx1})
	assert.False(t, mp.HasTx(tx1.Hash))
	assert.False(t, mp.HasNonce(tx1.Signer, tx1.Nonce))
	assert.Equal(t, 2, mp.Len())

	got, ok := mp.Get(tx2.Hash)
	require.True(t, ok)
	assert.Equal(t, tx2.Hash, got.Hash)

	mp.Prune(func(tx blockchain.Transaction) bool {
		return tx.Hash == tx2.Hash
	})
	assert.Equal(t, 1, mp.Len())
	assert.True(t, mp.HasTx(tx3.Hash))
}
