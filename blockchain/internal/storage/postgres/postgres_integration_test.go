//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/storage/postgres"
)

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	require.NotEmpty(t, dbURL, "TEST_DATABASE_URL must be set for integration tests")
	require.Contains(t, dbURL, "chain_test", "TEST_DATABASE_URL must point to chain_test database")
	return dbURL
}

func resetPublicSchema(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;")
	require.NoError(t, err)
}

func TestBlockStoreAppendOnlyAndRoundtrip(t *testing.T) {
	ctx := context.Background()
	dbURL := testDatabaseURL(t)

	pool, err := postgres.OpenPool(ctx, dbURL)
	require.NoError(t, err)
	defer pool.Close()

	resetPublicSchema(t, ctx, pool)

	// Migrations must be idempotent when run twice.
	require.NoError(t, postgres.MigrateNode(dbURL))
	require.NoError(t, postgres.MigrateNode(dbURL))

	store := postgres.NewBlockStore(pool)

	_, exists, err := store.Head(ctx)
	require.NoError(t, err)
	assert.False(t, exists)

	genesis, err := blockchain.LoadGenesis("../../../deployments/genesis.json")
	require.NoError(t, err)
	b0, err := genesis.BuildGenesisBlock()
	require.NoError(t, err)

	// Height mismatch rejected on empty store.
	err = store.Append(ctx, blockchain.Block{Height: 1})
	require.Error(t, err)
	assert.True(t, errors.Is(err, blockchain.ErrInvalidHeight))

	// Append genesis block.
	require.NoError(t, store.Append(ctx, b0))

	// Build block 1 with special characters (&, <, >, unicode) in payload.
	payload, err := json.Marshal(struct {
		ProjectID string `json:"project_id"`
		Name      string `json:"name"`
	}{
		ProjectID: "prj-pg-1",
		Name:      "Jembatan & Drainase <Desa> — Sukamaju ✓",
	})
	require.NoError(t, err)

	_, apiPriv := blockchain.DeterministicKeyPair(genesis.ChainID, "api-gateway")
	tx := blockchain.Transaction{
		ChainID:     genesis.ChainID,
		Type:        blockchain.TxProjectCreated,
		Signer:      "api-gateway",
		Actor:       "admin",
		ActorRole:   blockchain.RoleAdmin,
		Nonce:       "pg-nonce-1",
		TimestampMs: genesis.GenesisTimeMs + 1000,
		Payload:     payload,
	}
	require.NoError(t, blockchain.SignTransaction(&tx, apiPriv))

	rec := blockchain.Receipt{
		TxHash: tx.Hash,
		Status: blockchain.ReceiptAccepted,
		Codes:  []string{},
	}
	txRoot, err := blockchain.ComputeTxRoot([]blockchain.Transaction{tx})
	require.NoError(t, err)
	receiptRoot, err := blockchain.ComputeReceiptRoot([]blockchain.Receipt{rec})
	require.NoError(t, err)

	b1 := blockchain.Block{
		ChainID:      genesis.ChainID,
		Height:       1,
		PrevHash:     b0.Hash,
		TimestampMs:  genesis.GenesisTimeMs + 2000,
		TxRoot:       txRoot,
		ReceiptRoot:  receiptRoot,
		Proposer:     "node1",
		Transactions: []blockchain.Transaction{tx},
		Receipts:     []blockchain.Receipt{rec},
		Signatures:   []blockchain.Vote{},
	}
	b1.Hash = blockchain.HashBlockHeader(b1)
	_, n1Priv := blockchain.DeterministicKeyPair(genesis.ChainID, "node1")
	_, n2Priv := blockchain.DeterministicKeyPair(genesis.ChainID, "node2")
	v1, err := blockchain.SignVote("node1", b1.Hash, n1Priv)
	require.NoError(t, err)
	v2, err := blockchain.SignVote("node2", b1.Hash, n2Priv)
	require.NoError(t, err)
	b1.Signatures = blockchain.SortVotes([]blockchain.Vote{v1, v2})

	require.NoError(t, store.Append(ctx, b1))

	// Wrong height (skipping height 2 -> 3 or repeating 1) rejected.
	bSkip := b1
	bSkip.Height = 3
	err = store.Append(ctx, bSkip)
	require.Error(t, err)
	assert.True(t, errors.Is(err, blockchain.ErrInvalidHeight))

	// Roundtrip load and verify hashes are byte-for-byte intact.
	got1, err := store.GetByHeight(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, b1.Hash, got1.Hash)
	assert.Equal(t, b1.Hash, blockchain.HashBlockHeader(got1))
	assert.Equal(t, tx.Hash, blockchain.HashTransaction(got1.Transactions[0]))
	assert.True(t, blockchain.IsCanonicalPayload(got1.Transactions[0].Payload))
	assert.Equal(t, payload, []byte(got1.Transactions[0].Payload))

	head, exists, err := store.Head(ctx)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, uint64(1), head.Height)

	rng, err := store.Range(ctx, 0, 10)
	require.NoError(t, err)
	require.Len(t, rng, 2)

	// Append-only triggers MUST reject UPDATE, DELETE, and TRUNCATE.
	_, err = pool.Exec(ctx, "UPDATE blocks SET proposer = 'evil' WHERE height = 1")
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "append-only")

	_, err = pool.Exec(ctx, "DELETE FROM blocks WHERE height = 1")
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "append-only")

	_, err = pool.Exec(ctx, "TRUNCATE blocks")
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "append-only")
}

func TestAPIRepoAndMigrationsIdempotent(t *testing.T) {
	ctx := context.Background()
	dbURL := testDatabaseURL(t)

	pool, err := postgres.OpenPool(ctx, dbURL)
	require.NoError(t, err)
	defer pool.Close()

	resetPublicSchema(t, ctx, pool)

	// API migrations idempotent when run twice.
	require.NoError(t, postgres.MigrateAPI(dbURL))
	require.NoError(t, postgres.MigrateAPI(dbURL))

	repo := postgres.NewAPIRepo(pool)
	require.NoError(t, repo.Ping(ctx))

	// Users upsert + fetch.
	uid, err := uuid.NewV7()
	require.NoError(t, err)
	require.NoError(t, repo.UpsertUser(ctx, postgres.User{
		ID:           uid.String(),
		Username:     "admin",
		PasswordHash: "$2a$10$hash",
		Role:         "ADMIN",
	}))
	u, err := repo.GetUserByUsername(ctx, "admin")
	require.NoError(t, err)
	assert.Equal(t, "ADMIN", u.Role)

	// Idempotency keys insert + conflict detection.
	reqHash := blockchain.HashBytes([]byte("req-body"))
	txHash := blockchain.HashBytes([]byte("tx-1"))
	stored, created, err := repo.InsertIdempotencyKey(ctx, postgres.IdempotencyRecord{
		Actor:       "admin",
		Key:         "key-1",
		RequestHash: reqHash,
		TxHash:      txHash,
	})
	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, txHash, stored.TxHash)

	stored2, created2, err := repo.InsertIdempotencyKey(ctx, postgres.IdempotencyRecord{
		Actor:       "admin",
		Key:         "key-1",
		RequestHash: blockchain.HashBytes([]byte("other-body")),
		TxHash:      blockchain.HashBytes([]byte("tx-2")),
	})
	require.NoError(t, err)
	assert.False(t, created2)
	assert.Equal(t, reqHash, stored2.RequestHash)
	assert.Equal(t, txHash, stored2.TxHash)

	// Files upsert + get.
	fileHash := blockchain.HashBytes([]byte("pdf-bytes"))
	require.NoError(t, repo.UpsertFile(ctx, postgres.FileRecord{
		SHA256:     fileHash,
		FileName:   "invoice.pdf",
		Mime:       "application/pdf",
		SizeBytes:  1024,
		UploadedBy: "admin",
	}))
	f, err := repo.GetFileBySHA256(ctx, fileHash)
	require.NoError(t, err)
	assert.Equal(t, "invoice.pdf", f.FileName)

	// Citizen reports create + update tx_hash + list.
	repID, err := uuid.NewV7()
	require.NoError(t, err)
	contact := "08123456789"
	require.NoError(t, repo.CreateCitizenReport(ctx, postgres.CitizenReportRecord{
		ID:          repID.String(),
		ProjectID:   "prj-1",
		Category:    "QUALITY",
		Description: "Retak di pilar jembatan",
		Contact:     &contact,
		ContentHash: blockchain.HashBytes([]byte("content")),
	}))
	require.NoError(t, repo.UpdateCitizenReportTxHash(ctx, repID.String(), txHash))
	list, err := repo.ListCitizenReportsByProject(ctx, "prj-1", 20, 0)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NotNil(t, list[0].TxHash)
	assert.Equal(t, txHash, *list[0].TxHash)
}
