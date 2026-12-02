package blockchain_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/storage/memstore"
)

type acceptAllExecutor struct {
	commits int
}

func (e *acceptAllExecutor) Execute(txs []blockchain.Transaction, _ int64) ([]blockchain.Receipt, func(), error) {
	receipts := make([]blockchain.Receipt, len(txs))
	for i, tx := range txs {
		receipts[i] = blockchain.Receipt{
			TxHash: tx.Hash,
			Status: blockchain.ReceiptAccepted,
			Codes:  []string{},
		}
	}
	return receipts, func() {
		e.commits++
	}, nil
}

type rejectAllExecutor struct{}

func (e *rejectAllExecutor) Execute(txs []blockchain.Transaction, _ int64) ([]blockchain.Receipt, func(), error) {
	receipts := make([]blockchain.Receipt, len(txs))
	for i, tx := range txs {
		receipts[i] = blockchain.Receipt{
			TxHash: tx.Hash,
			Status: blockchain.ReceiptRejected,
			Codes:  []string{"ERR_TEST_REJECTED"},
		}
	}
	return receipts, func() {}, nil
}

// tamperingStore wraps an append-only store for testing corruption detection without adding mutation methods to memstore.
type tamperingStore struct {
	inner        blockchain.BlockStore
	tamperHeight uint64
	oldBytes     []byte
	newBytes     []byte
}

func (s *tamperingStore) Append(ctx context.Context, block blockchain.Block) error {
	return s.inner.Append(ctx, block)
}

func (s *tamperingStore) Head(ctx context.Context) (blockchain.Block, bool, error) {
	return s.inner.Head(ctx)
}

func (s *tamperingStore) GetByHeight(ctx context.Context, height uint64) (blockchain.Block, error) {
	blk, err := s.inner.GetByHeight(ctx, height)
	if err != nil {
		return blockchain.Block{}, err
	}
	if height == s.tamperHeight {
		raw, err := json.Marshal(blk)
		if err != nil {
			return blockchain.Block{}, err
		}
		tampered := bytes.Replace(raw, s.oldBytes, s.newBytes, 1)
		var out blockchain.Block
		if err := json.Unmarshal(tampered, &out); err != nil {
			return blockchain.Block{}, err
		}
		return out, nil
	}
	return blk, nil
}

func (s *tamperingStore) Range(ctx context.Context, from uint64, limit int) ([]blockchain.Block, error) {
	blocks, err := s.inner.Range(ctx, from, limit)
	if err != nil {
		return nil, err
	}
	for i := range blocks {
		if blocks[i], err = s.GetByHeight(ctx, from+uint64(i)); err != nil {
			return nil, err
		}
	}
	return blocks, nil
}

func loadDevGenesis(t *testing.T) *blockchain.Genesis {
	t.Helper()
	g, err := blockchain.LoadGenesis("../../deployments/genesis.json")
	require.NoError(t, err)
	return g
}

func makeSignedTx(t *testing.T, chainID, txType, signer, nonce string, ts int64, projectID, note string, priv ed25519.PrivateKey) blockchain.Transaction {
	t.Helper()
	payload, err := json.Marshal(struct {
		ProjectID string `json:"project_id"`
		Note      string `json:"note"`
	}{
		ProjectID: projectID,
		Note:      note,
	})
	require.NoError(t, err)

	tx := blockchain.Transaction{
		ChainID:     chainID,
		Type:        txType,
		Signer:      signer,
		Actor:       "admin",
		ActorRole:   blockchain.RoleAdmin,
		Nonce:       nonce,
		TimestampMs: ts,
		Payload:     payload,
	}
	require.NoError(t, blockchain.SignTransaction(&tx, priv))
	return tx
}

func signQuorumBlock(t *testing.T, chainID string, blk *blockchain.Block, validatorIDs ...string) {
	t.Helper()
	votes := make([]blockchain.Vote, 0, len(validatorIDs))
	for _, id := range validatorIDs {
		_, priv := blockchain.DeterministicKeyPair(chainID, id)
		vote, err := blockchain.SignVote(id, blk.Hash, priv)
		require.NoError(t, err)
		votes = append(votes, vote)
	}
	blk.Signatures = blockchain.SortVotes(votes)
}

func TestGenesisIdenticalAcrossThreeNodes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hashes := make([]string, 3)
	for i := range 3 {
		g := loadDevGenesis(t)
		chain := blockchain.NewChain(g, memstore.New(), &acceptAllExecutor{})
		require.NoError(t, chain.Init(ctx))
		hashes[i] = chain.Head().Hash
	}

	assert.Equal(t, hashes[0], hashes[1])
	assert.Equal(t, hashes[1], hashes[2])
	assert.Equal(t, blockchain.GenesisHash, hashes[0])
}

func TestGenesisMessageTamperDetection(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	store := memstore.New()
	chain := blockchain.NewChain(g, store, &acceptAllExecutor{})
	require.NoError(t, chain.Init(ctx))

	//  genesis coinbase tx is indexed and queryable (implicit hex, not plaintext).
	loc, ok := chain.GetTx(blockchain.GenesisTxHash)
	require.True(t, ok)
	assert.Equal(t, uint64(0), loc.BlockHeight)
	assert.Contains(t, string(loc.Tx.Payload), blockchain.GenesisHex)
	assert.NotContains(t, string(loc.Tx.Payload), "MKRI")

	// Tampering 1 byte of the  genesis coinbase hex in block 0 must fail VerifyFromStore at height 0.
	tampered := &tamperingStore{
		inner:        store,
		tamperHeight: 0,
		oldBytes:     []byte("4d4b5249"),
		newBytes:     []byte("4d4b5248"),
	}
	tamperedChain := blockchain.NewChain(g, tampered, &acceptAllExecutor{})
	res := tamperedChain.VerifyFromStore(ctx, func() blockchain.Executor { return &acceptAllExecutor{} })
	assert.False(t, res.Valid)
	require.NotNil(t, res.FirstInvalidHeight)
	assert.Equal(t, uint64(0), *res.FirstInvalidHeight)

	err := tamperedChain.Init(ctx)
	require.Error(t, err)
	assert.True(t, errors.Is(err, blockchain.ErrGenesisMismatch))
}

func TestValidateTxStateless(t *testing.T) {
	t.Parallel()

	g := loadDevGenesis(t)
	v := blockchain.NewValidator(g, blockchain.NewValidatorSet(g))
	nowMs := g.GenesisTimeMs + 60_000
	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	_, workerPriv := blockchain.DeterministicKeyPair(g.ChainID, "payment-orchestrator")
	_, otherPriv, err := blockchain.GenerateKeyPair()
	require.NoError(t, err)

	validTx := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "nonce-1", nowMs, "p1", "ok", apiPriv)

	tests := []struct {
		name     string
		mutate   func() blockchain.Transaction
		hasTx    func(string) bool
		hasNonce func(string, string) bool
		wantCode string
	}{
		{
			name:   "valid transaction",
			mutate: func() blockchain.Transaction { return validTx },
		},
		{
			name: "chain id mismatch",
			mutate: func() blockchain.Transaction {
				tx := validTx
				tx.ChainID = "other-chain"
				return tx
			},
			wantCode: blockchain.ErrCodeChainIDMismatch,
		},
		{
			name: "unknown signer",
			mutate: func() blockchain.Transaction {
				tx := validTx
				tx.Signer = "ghost"
				return tx
			},
			wantCode: blockchain.ErrCodeUnknownSigner,
		},
		{
			name: "signer not allowed for tx type",
			mutate: func() blockchain.Transaction {
				return makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "payment-orchestrator", "nonce-w1", nowMs, "p1", "denied", workerPriv)
			},
			wantCode: blockchain.ErrCodeSignerNotAllowed,
		},
		{
			name: "non-canonical payload",
			mutate: func() blockchain.Transaction {
				tx := validTx
				tx.Payload = json.RawMessage(`{ "project_id": "p1" }`)
				tx.Hash = blockchain.HashTransaction(tx)
				sig, _ := blockchain.SignHash(apiPriv, tx.Hash)
				tx.Signature = sig
				return tx
			},
			wantCode: blockchain.ErrCodeNonCanonicalPayload,
		},
		{
			name: "hash mismatch",
			mutate: func() blockchain.Transaction {
				tx := validTx
				tx.Hash = blockchain.HashBytes([]byte("tampered"))
				return tx
			},
			wantCode: blockchain.ErrCodeHashMismatch,
		},
		{
			name: "bad signature from wrong key",
			mutate: func() blockchain.Transaction {
				return makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "nonce-2", nowMs, "p1", "wrong-key", otherPriv)
			},
			wantCode: blockchain.ErrCodeBadSignature,
		},
		{
			name: "expired tx",
			mutate: func() blockchain.Transaction {
				return makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "nonce-3", nowMs-11*60*1000, "p1", "old", apiPriv)
			},
			wantCode: blockchain.ErrCodeTxExpired,
		},
		{
			name: "future tx",
			mutate: func() blockchain.Transaction {
				return makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "nonce-4", nowMs+60*1000, "p1", "future", apiPriv)
			},
			wantCode: blockchain.ErrCodeTxFuture,
		},
		{
			name:     "duplicate tx hash",
			mutate:   func() blockchain.Transaction { return validTx },
			hasTx:    func(h string) bool { return h == validTx.Hash },
			wantCode: blockchain.ErrCodeDuplicateTx,
		},
		{
			name:     "duplicate nonce",
			mutate:   func() blockchain.Transaction { return validTx },
			hasNonce: func(s, n string) bool { return s == validTx.Signer && n == validTx.Nonce },
			wantCode: blockchain.ErrCodeDuplicateNonce,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := v.ValidateTxStateless(tc.mutate(), nowMs, tc.hasTx, tc.hasNonce)
			if tc.wantCode == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			var coded *blockchain.CodedError
			require.ErrorAs(t, err, &coded)
			assert.Equal(t, tc.wantCode, coded.ErrorCode())
		})
	}
}

func TestChainCommitVerifyAndTamperDetection(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	store := memstore.New()
	exec := &acceptAllExecutor{}
	chain := blockchain.NewChain(g, store, exec)
	require.NoError(t, chain.Init(ctx))

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	baseTime := g.GenesisTimeMs + 10_000

	for i := 1; i <= 5; i++ {
		txTime := baseTime + int64(i*1000)
		tx := makeSignedTx(
			t,
			g.ChainID,
			blockchain.TxProjectCreated,
			"api-gateway",
			fmt.Sprintf("nonce-%d", i),
			txTime,
			fmt.Sprintf("prj-%d", i),
			fmt.Sprintf("block-%d-payload-ok", i),
			apiPriv,
		)
		cand, err := chain.BuildCandidateBlock([]blockchain.Transaction{tx}, "node1", txTime+500)
		require.NoError(t, err)
		signQuorumBlock(t, g.ChainID, &cand, "node1", "node2")
		require.NoError(t, chain.CommitBlock(ctx, cand, blockchain.ValidateCommit, txTime+500))
	}

	assert.Equal(t, uint64(5), chain.Head().Height)
	assert.Equal(t, 5, exec.commits)

	// Full verification from Store passes.
	res := chain.VerifyFromStore(ctx, func() blockchain.Executor { return &acceptAllExecutor{} })
	assert.True(t, res.Valid)
	assert.Equal(t, uint64(5), res.Height)
	assert.Nil(t, res.FirstInvalidHeight)

	// Tamper 1 byte of payload in block 3 -> VerifyFromStore must fail at height 3.
	tampered := &tamperingStore{
		inner:        store,
		tamperHeight: 3,
		oldBytes:     []byte("block-3-payload-ok"),
		newBytes:     []byte("block-3-payload-XX"),
	}
	tamperedChain := blockchain.NewChain(g, tampered, &acceptAllExecutor{})
	verifyTampered := tamperedChain.VerifyFromStore(ctx, func() blockchain.Executor { return &acceptAllExecutor{} })
	assert.False(t, verifyTampered.Valid)
	require.NotNil(t, verifyTampered.FirstInvalidHeight)
	assert.Equal(t, uint64(3), *verifyTampered.FirstInvalidHeight)
	assert.NotEmpty(t, verifyTampered.Error)

	// Replay on startup with tampered store fails naming height 3.
	err := tamperedChain.Init(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "height 3")

	// Replay on fresh Chain with untampered store succeeds and matches head hash.
	replayedExec := &acceptAllExecutor{}
	replayed := blockchain.NewChain(g, store, replayedExec)
	require.NoError(t, replayed.Init(ctx))
	assert.Equal(t, chain.Head().Hash, replayed.Head().Hash)
	assert.Equal(t, 5, replayedExec.commits)
	assert.Len(t, replayed.ProjectTxs("prj-3"), 1)
}

func TestBlockValidationPrevHashHeightAndQuorum(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	store := memstore.New()
	chain := blockchain.NewChain(g, store, &acceptAllExecutor{})
	require.NoError(t, chain.Init(ctx))

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	nowMs := g.GenesisTimeMs + 10_000
	tx := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "nonce-q1", nowMs, "p1", "quorum", apiPriv)

	cand, err := chain.BuildCandidateBlock([]blockchain.Transaction{tx}, "node1", nowMs+100)
	require.NoError(t, err)

	// 1 signature rejected.
	oneSig := cand
	signQuorumBlock(t, g.ChainID, &oneSig, "node1")
	err = chain.CommitBlock(ctx, oneSig, blockchain.ValidateCommit, nowMs+100)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "quorum")

	// 2 signatures from SAME validator rejected.
	dupSig := cand
	_, n1Priv := blockchain.DeterministicKeyPair(g.ChainID, "node1")
	v1, err := blockchain.SignVote("node1", dupSig.Hash, n1Priv)
	require.NoError(t, err)
	dupSig.Signatures = []blockchain.Vote{v1, v1}
	err = chain.CommitBlock(ctx, dupSig, blockchain.ValidateCommit, nowMs+100)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate vote")

	// Wrong prev_hash rejected.
	badPrev := cand
	badPrev.PrevHash = blockchain.HashBytes([]byte("wrong-prev"))
	badPrev.Hash = blockchain.HashBlockHeader(badPrev)
	signQuorumBlock(t, g.ChainID, &badPrev, "node1", "node2")
	err = chain.CommitBlock(ctx, badPrev, blockchain.ValidateCommit, nowMs+100)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "prev_hash")

	// Jumped height rejected.
	badHeight := cand
	badHeight.Height = 3
	badHeight.Hash = blockchain.HashBlockHeader(badHeight)
	signQuorumBlock(t, g.ChainID, &badHeight, "node1", "node2")
	err = chain.CommitBlock(ctx, badHeight, blockchain.ValidateCommit, nowMs+100)
	require.Error(t, err)
	assert.True(t, errors.Is(err, blockchain.ErrInvalidHeight))

	// 2 signatures from distinct validators accepted.
	validBlock := cand
	signQuorumBlock(t, g.ChainID, &validBlock, "node1", "node3")
	require.NoError(t, chain.CommitBlock(ctx, validBlock, blockchain.ValidateCommit, nowMs+100))
	assert.Equal(t, uint64(1), chain.Head().Height)
}

func TestGenesisMismatchOnInit(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g1 := loadDevGenesis(t)
	store := memstore.New()
	c1 := blockchain.NewChain(g1, store, &acceptAllExecutor{})
	require.NoError(t, c1.Init(ctx))

	g2 := loadDevGenesis(t)
	g2.GenesisTimeMs++
	c2 := blockchain.NewChain(g2, store, &acceptAllExecutor{})
	err := c2.Init(ctx)
	require.Error(t, err)
	assert.True(t, errors.Is(err, blockchain.ErrGenesisMismatch))
}

func TestChainIndexesRejections(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	store := memstore.New()
	chain := blockchain.NewChain(g, store, &rejectAllExecutor{})
	require.NoError(t, chain.Init(ctx))

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	nowMs := g.GenesisTimeMs + 10_000
	tx := makeSignedTx(t, g.ChainID, blockchain.TxDisbursementRequested, "api-gateway", "nonce-r1", nowMs, "prj-rej", "bad", apiPriv)

	cand, err := chain.BuildCandidateBlock([]blockchain.Transaction{tx}, "node1", nowMs+100)
	require.NoError(t, err)
	require.NoError(t, chain.ValidateProposal(cand, nowMs+100))
	signQuorumBlock(t, g.ChainID, &cand, "node1", "node2")
	require.NoError(t, chain.CommitBlock(ctx, cand, blockchain.ValidateCommit, nowMs+100))

	loc, ok := chain.GetTx(tx.Hash)
	require.True(t, ok)
	assert.Equal(t, blockchain.ReceiptRejected, loc.Receipt.Status)
	assert.True(t, chain.HasTx(tx.Hash))
	assert.True(t, chain.HasNonce("api-gateway", "nonce-r1"))
	assert.Len(t, chain.Rejections(""), 1)
	assert.Len(t, chain.Rejections("prj-rej"), 1)
	assert.Empty(t, chain.Rejections("other"))
	assert.Len(t, chain.ProjectTxs("prj-rej"), 1)
}

func TestGenesisValidationErrorsAndEdgeCases(t *testing.T) {
	t.Parallel()

	g := loadDevGenesis(t)
	assert.Equal(t, 2, g.Quorum())
	_, ok := g.ValidatorPubKey("missing")
	assert.False(t, ok)
	_, ok = g.SignerPubKey("missing")
	assert.False(t, ok)
	assert.False(t, g.IsTxTypeAllowed("missing", blockchain.TxProjectCreated))

	_, err := blockchain.LoadGenesis("does-not-exist.json")
	require.Error(t, err)

	badCases := []string{
		`not-json`,
		`{"chain_id":"","genesis_time_ms":1,"validators":[{"id":"n1","public_key":"abc"}]}`,
		`{"chain_id":"c","genesis_time_ms":0,"validators":[{"id":"n1","public_key":"abc"}]}`,
		`{"chain_id":"c","genesis_time_ms":1,"validators":[]}`,
		`{"chain_id":"c","genesis_time_ms":1,"validators":[{"id":"","public_key":"abc"}]}`,
		`{"chain_id":"c","genesis_time_ms":1,"validators":[{"id":"n1","public_key":"bad"}]}`,
	}
	for i, raw := range badCases {
		t.Run(fmt.Sprintf("bad-genesis-%d", i), func(t *testing.T) {
			t.Parallel()
			_, err := blockchain.ParseGenesis([]byte(raw))
			require.Error(t, err)
		})
	}
}

func TestBlockValidationEdgeCasesAndPaymentIndexing(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	store := memstore.New()
	chain := blockchain.NewChain(g, store, &acceptAllExecutor{})
	require.NoError(t, chain.Init(ctx))

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	_, workerPriv := blockchain.DeterministicKeyPair(g.ChainID, "payment-orchestrator")
	nowMs := g.GenesisTimeMs + 10_000

	disbTx := makeSignedTx(t, g.ChainID, blockchain.TxDisbursementRequested, "api-gateway", "n-d1", nowMs, "prj-pay", "disb", apiPriv)
	cand, err := chain.BuildCandidateBlock([]blockchain.Transaction{disbTx}, "node1", nowMs+100)
	require.NoError(t, err)

	// Test ValidateVote valid and invalid.
	_, n1Priv := blockchain.DeterministicKeyPair(g.ChainID, "node1")
	vote, err := blockchain.SignVote("node1", cand.Hash, n1Priv)
	require.NoError(t, err)
	require.NoError(t, chain.Validator().ValidateVote(cand.Hash, vote))
	require.Error(t, chain.Validator().ValidateVote(blockchain.HashBytes([]byte("other")), vote))
	require.Error(t, chain.Validator().ValidateVote(cand.Hash, blockchain.Vote{ValidatorID: "unknown", BlockHash: cand.Hash, Signature: vote.Signature}))
	require.Error(t, chain.Validator().ValidateVote(cand.Hash, blockchain.Vote{ValidatorID: "node2", BlockHash: cand.Hash, Signature: vote.Signature}))

	// Any current validator may propose (rotation); a non-validator proposer is rejected.
	otherProp := cand
	otherProp.Proposer = "node2"
	otherProp.Hash = blockchain.HashBlockHeader(otherProp)
	require.NoError(t, chain.ValidateProposal(otherProp, nowMs+100))
	badProp := cand
	badProp.Proposer = "outsider"
	badProp.Hash = blockchain.HashBlockHeader(badProp)
	require.Error(t, chain.ValidateProposal(badProp, nowMs+100))

	// Timestamp <= head rejected.
	badTs := cand
	badTs.TimestampMs = g.GenesisTimeMs
	badTs.Hash = blockchain.HashBlockHeader(badTs)
	require.Error(t, chain.ValidateProposal(badTs, nowMs+100))

	// Tampered receipt rejected.
	badRec := cand
	badRec.Receipts = []blockchain.Receipt{{TxHash: disbTx.Hash, Status: blockchain.ReceiptRejected, Codes: []string{"FAKE"}}}
	badRec.ReceiptRoot, _ = blockchain.ComputeReceiptRoot(badRec.Receipts)
	badRec.Hash = blockchain.HashBlockHeader(badRec)
	require.Error(t, chain.ValidateProposal(badRec, nowMs+100))

	// Commit block 1 (DISBURSEMENT_REQUESTED).
	signQuorumBlock(t, g.ChainID, &cand, "node1", "node2")
	require.NoError(t, chain.CommitBlock(ctx, cand, blockchain.ValidateCommit, nowMs+100))

	// Commit block 2 (PAYMENT_STATUS_RECORDED referencing disbTx.Hash -> linked to prj-pay).
	payPayload, err := json.Marshal(struct {
		PaymentID string `json:"payment_id"`
		Status    string `json:"status"`
	}{
		PaymentID: disbTx.Hash,
		Status:    "PAID",
	})
	require.NoError(t, err)
	payTx := blockchain.Transaction{
		ChainID:     g.ChainID,
		Type:        blockchain.TxPaymentStatusRecorded,
		Signer:      "payment-orchestrator",
		Actor:       "system",
		ActorRole:   blockchain.RoleSystem,
		Nonce:       "n-w1",
		TimestampMs: nowMs + 200,
		Payload:     payPayload,
	}
	require.NoError(t, blockchain.SignTransaction(&payTx, workerPriv))

	cand2, err := chain.BuildCandidateBlock([]blockchain.Transaction{payTx}, "node1", nowMs+300)
	require.NoError(t, err)
	signQuorumBlock(t, g.ChainID, &cand2, "node1", "node3")
	require.NoError(t, chain.CommitBlock(ctx, cand2, blockchain.ValidateCommit, nowMs+300))

	assert.Len(t, chain.ProjectTxs("prj-pay"), 2)

	got1, err := chain.GetBlock(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, cand.Hash, got1.Hash)

	rng, err := chain.RangeBlocks(ctx, 0, 10)
	require.NoError(t, err)
	assert.Len(t, rng, 3)
}

func TestChainReadDetectsStoreTamperingWhileRunning(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	store := &tamperingStore{
		inner:        memstore.New(),
		tamperHeight: 99, // nothing tampered yet
		oldBytes:     []byte("block-2-payload-ok"),
		newBytes:     []byte("block-2-payload-XX"),
	}
	chain := blockchain.NewChain(g, store, &acceptAllExecutor{})
	require.NoError(t, chain.Init(ctx))

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	baseTime := g.GenesisTimeMs + 10_000
	for i := 1; i <= 3; i++ {
		txTime := baseTime + int64(i*1000)
		tx := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway",
			fmt.Sprintf("nonce-%d", i), txTime, fmt.Sprintf("prj-%d", i), fmt.Sprintf("block-%d-payload-ok", i), apiPriv)
		cand, err := chain.BuildCandidateBlock([]blockchain.Transaction{tx}, "node1", txTime+500)
		require.NoError(t, err)
		signQuorumBlock(t, g.ChainID, &cand, "node1", "node2")
		require.NoError(t, chain.CommitBlock(ctx, cand, blockchain.ValidateCommit, txTime+500))
	}

	rng, err := chain.RangeBlocks(ctx, 0, 10)
	require.NoError(t, err)
	require.Len(t, rng, 4)

	// Someone edits block 2 on disk while the node runs.
	store.tamperHeight = 2

	_, err = chain.GetBlock(ctx, 2)
	require.ErrorIs(t, err, blockchain.ErrBlockTampered)
	_, err = chain.RangeBlocks(ctx, 0, 10)
	require.ErrorIs(t, err, blockchain.ErrBlockTampered)

	got1, err := chain.GetBlock(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), got1.Height)
}
