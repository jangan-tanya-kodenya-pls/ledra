package blockchain_test

import (
	"context"
	"crypto/ed25519"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/storage/memstore"
)

func TestValidatorGovernanceJoinApproveRemoveAndReplay(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	store := memstore.New()
	chain := blockchain.NewChain(g, store, &acceptAllExecutor{})
	require.NoError(t, chain.Init(ctx))

	keys := map[string]ed25519.PrivateKey{}
	for _, id := range []string{"node1", "node2", "node3"} {
		_, keys[id] = blockchain.DeterministicKeyPair(g.ChainID, id)
	}
	xPub, xPriv, err := blockchain.GenerateKeyPair()
	require.NoError(t, err)
	keys["lembaga-x"] = xPriv

	now := g.GenesisTimeMs + 10_000
	gov := func(txType, signer string, payload any) blockchain.Transaction {
		tx, err := blockchain.NewGovernanceTx(g.ChainID, txType, signer, payload, keys[signer], now)
		require.NoError(t, err)
		return tx
	}
	commit := func(proposer string, voters []string, txs ...blockchain.Transaction) blockchain.Block {
		now += 1000
		cand, err := chain.BuildCandidateBlock(txs, proposer, now)
		require.NoError(t, err)
		for _, id := range voters {
			v, err := blockchain.SignVote(id, cand.Hash, keys[id])
			require.NoError(t, err)
			cand.Signatures = append(cand.Signatures, v)
		}
		require.NoError(t, chain.CommitBlock(ctx, cand, blockchain.ValidateCommit, now))
		return cand
	}
	vote := func(signer, action string) blockchain.Transaction {
		return gov(blockchain.TxValidatorVote, signer, blockchain.ValidatorVotePayload{CandidateID: "lembaga-x", Action: action})
	}
	set := chain.Validators()

	// 1. Anyone can join directly: the join request is self-signed and adds the validator immediately.
	// An unknown key still cannot vote before joining.
	join := gov(blockchain.TxValidatorJoinRequested, "lembaga-x", blockchain.ValidatorJoinPayload{
		ValidatorID: "lembaga-x", PublicKey: blockchain.EncodePublicKey(xPub),
		URL: "https://x.example:9000", Organization: "Lembaga X",
	})
	require.NoError(t, chain.Validator().ValidateTxStateless(join, now, nil, nil))
	require.Error(t, chain.Validator().ValidateTxStateless(vote("lembaga-x", blockchain.VoteAdd), now, nil, nil))

	blk := commit("node1", []string{"node1", "node2"}, join)
	assert.Equal(t, blockchain.EventValidatorAdded, blk.Receipts[0].Event)
	assert.True(t, set.IsMember("lembaga-x"))
	assert.Equal(t, 3, set.Quorum(), "4 validators -> majority 3")
	assert.Empty(t, set.Snapshot().Applications)

	// 2. Re-joining while already a member is rejected.
	rejoin := gov(blockchain.TxValidatorJoinRequested, "lembaga-x", blockchain.ValidatorJoinPayload{
		ValidatorID: "lembaga-x", PublicKey: blockchain.EncodePublicKey(xPub),
		URL: "https://x.example:9000", Organization: "Lembaga X",
	})
	blk = commit("node1", []string{"node1", "node2", "node3"}, rejoin)
	assert.Equal(t, []string{blockchain.CodeGovAlreadyMember}, blk.Receipts[0].Codes)

	// 3. From the next block on, 2 votes are no longer a quorum; the new validator may propose and vote.
	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	now += 1000
	tx := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "after-join", now, "p-x", "x", apiPriv)
	cand, err := chain.BuildCandidateBlock([]blockchain.Transaction{tx}, "lembaga-x", now+500)
	require.NoError(t, err)
	signQuorumBlock(t, g.ChainID, &cand, "node1", "node2")
	require.Error(t, chain.CommitBlock(ctx, cand, blockchain.ValidateCommit, now+500))
	xVote, err := blockchain.SignVote("lembaga-x", cand.Hash, xPriv)
	require.NoError(t, err)
	cand.Signatures = append(cand.Signatures, xVote)
	require.NoError(t, chain.CommitBlock(ctx, cand, blockchain.ValidateCommit, now+500))

	// 4. A majority can remove a validator (duplicate votes are rejected), and an ex-member cannot vote.
	blk = commit("node1", []string{"node1", "node2", "node3"},
		vote("node1", blockchain.VoteRemove), vote("node1", blockchain.VoteRemove),
		vote("node2", blockchain.VoteRemove), vote("node3", blockchain.VoteRemove))
	assert.Equal(t, blockchain.ReceiptAccepted, blk.Receipts[0].Status)
	assert.Equal(t, []string{blockchain.CodeGovDuplicateVote}, blk.Receipts[1].Codes)
	assert.Equal(t, blockchain.EventValidatorRemoved, blk.Receipts[3].Event)
	assert.False(t, set.IsMember("lembaga-x"))
	assert.Equal(t, 2, set.Quorum())

	blk = commit("node1", []string{"node1", "node2"}, vote("lembaga-x", blockchain.VoteRemove))
	assert.Equal(t, []string{blockchain.CodeGovNotValidator}, blk.Receipts[0].Codes)

	// 5. Re-applying under the same id with another key is refused.
	_, otherPriv, err := blockchain.GenerateKeyPair()
	require.NoError(t, err)
	keys["lembaga-x"] = otherPriv
	hijack := gov(blockchain.TxValidatorJoinRequested, "lembaga-x", blockchain.ValidatorJoinPayload{
		ValidatorID: "lembaga-x", PublicKey: blockchain.EncodePublicKey(otherPriv.Public().(ed25519.PublicKey)), URL: "https://evil.example",
	})
	blk = commit("node1", []string{"node1", "node2"}, hijack)
	assert.Equal(t, []string{blockchain.CodeGovIDTaken}, blk.Receipts[0].Codes)

	// 6. Restart replay and independent verification rebuild the same validator set.
	replayed := blockchain.NewChain(g, store, &acceptAllExecutor{})
	require.NoError(t, replayed.Init(ctx))
	assert.Equal(t, set.Snapshot(), replayed.Validators().Snapshot())
	res := chain.VerifyFromStore(ctx, func() blockchain.Executor { return &acceptAllExecutor{} })
	assert.True(t, res.Valid, res.Error)
}

func TestJoinRequestStatelessRules(t *testing.T) {
	t.Parallel()

	g := loadDevGenesis(t)
	v := blockchain.NewValidator(g, blockchain.NewValidatorSet(g))
	pub, priv, err := blockchain.GenerateKeyPair()
	require.NoError(t, err)
	now := g.GenesisTimeMs + 10_000

	for name, p := range map[string]blockchain.ValidatorJoinPayload{
		"signer mismatch":   {ValidatorID: "someone-else", PublicKey: blockchain.EncodePublicKey(pub), URL: "https://x.example"},
		"bad url":           {ValidatorID: "x", PublicKey: blockchain.EncodePublicKey(pub), URL: "ftp://x.example"},
		"bad id charset":    {ValidatorID: "x=y", PublicKey: blockchain.EncodePublicKey(pub), URL: "https://x.example"},
		"genesis signer id": {ValidatorID: "api-gateway", PublicKey: blockchain.EncodePublicKey(pub), URL: "https://x.example"},
	} {
		signer := p.ValidatorID
		if name == "signer mismatch" {
			signer = "x"
		}
		tx, err := blockchain.NewGovernanceTx(g.ChainID, blockchain.TxValidatorJoinRequested, signer, p, priv, now)
		require.NoError(t, err)
		assert.Error(t, v.ValidateTxStateless(tx, now, nil, nil), name)
	}

	// Signed with a different key than the one in the payload.
	_, wrongPriv, err := blockchain.GenerateKeyPair()
	require.NoError(t, err)
	tx, err := blockchain.NewGovernanceTx(g.ChainID, blockchain.TxValidatorJoinRequested, "x",
		blockchain.ValidatorJoinPayload{ValidatorID: "x", PublicKey: blockchain.EncodePublicKey(pub), URL: "https://x.example"}, wrongPriv, now)
	require.NoError(t, err)
	assert.Error(t, v.ValidateTxStateless(tx, now, nil, nil))
}
