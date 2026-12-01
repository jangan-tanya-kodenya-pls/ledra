package blockchain_test

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
)

func TestCryptoSignAndVerify(t *testing.T) {
	t.Parallel()

	pub1, priv1, err := blockchain.GenerateKeyPair()
	require.NoError(t, err)
	pub2, _, err := blockchain.GenerateKeyPair()
	require.NoError(t, err)

	seedEnc := blockchain.EncodePrivateKeySeed(priv1)
	decodedPriv, err := blockchain.DecodePrivateKeySeed(seedEnc)
	require.NoError(t, err)
	assert.Equal(t, priv1, decodedPriv)

	pubEnc := blockchain.EncodePublicKey(pub1)
	decodedPub, err := blockchain.DecodePublicKey(pubEnc)
	require.NoError(t, err)
	assert.Equal(t, pub1, decodedPub)

	hash := blockchain.HashBytes([]byte("payload"))
	sig, err := blockchain.SignHash(priv1, hash)
	require.NoError(t, err)

	assert.True(t, blockchain.VerifyHashSignature(pub1, hash, sig))
	assert.False(t, blockchain.VerifyHashSignature(pub2, hash, sig))
	assert.False(t, blockchain.VerifyHashSignature(pub1, blockchain.HashBytes([]byte("other")), sig))
	assert.False(t, blockchain.VerifyHashSignature(pub1, hash, "not-valid-base64!!!"))
	assert.False(t, blockchain.VerifyHashSignature(pub1, hash, base64.StdEncoding.EncodeToString([]byte("short"))))
}

func TestCryptoKeyDecodeErrors(t *testing.T) {
	t.Parallel()

	_, err := blockchain.DecodePrivateKeySeed("%%%")
	require.Error(t, err)

	_, err = blockchain.DecodePrivateKeySeed(base64.StdEncoding.EncodeToString([]byte("too-short")))
	require.Error(t, err)

	_, err = blockchain.DecodePublicKey("%%%")
	require.Error(t, err)

	_, err = blockchain.DecodePublicKey(base64.StdEncoding.EncodeToString([]byte("too-short")))
	require.Error(t, err)
}

func TestSignTransactionAndVote(t *testing.T) {
	t.Parallel()

	pub, priv := blockchain.DeterministicKeyPair("golang-blockchain-dev", "api-gateway")
	payload, err := json.Marshal(struct {
		ProjectID string `json:"project_id"`
	}{ProjectID: "p1"})
	require.NoError(t, err)

	tx := blockchain.Transaction{
		ChainID:     "golang-blockchain-dev",
		Type:        blockchain.TxProjectCreated,
		Signer:      "api-gateway",
		Actor:       "admin",
		ActorRole:   blockchain.RoleAdmin,
		Nonce:       "n1",
		TimestampMs: 1767225601000,
		Payload:     payload,
	}
	require.NoError(t, blockchain.SignTransaction(&tx, priv))
	assert.True(t, blockchain.VerifyHashSignature(pub, tx.Hash, tx.Signature))

	// Non-canonical payload rejected by SignTransaction.
	badTx := tx
	badTx.Payload = json.RawMessage(`{ "project_id": "p1" }`)
	err = blockchain.SignTransaction(&badTx, priv)
	require.Error(t, err)
	var coded *blockchain.CodedError
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, blockchain.ErrCodeNonCanonicalPayload, coded.ErrorCode())

	// Vote signing & verification.
	vPub, vPriv := blockchain.DeterministicKeyPair("golang-blockchain-dev", "node1")
	blockHash := blockchain.HashBytes([]byte("block-1"))
	vote, err := blockchain.SignVote("node1", blockHash, vPriv)
	require.NoError(t, err)
	assert.True(t, blockchain.VerifyHashSignature(vPub, blockHash, vote.Signature))
}
