package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang-blockchain/internal/blockchain"
)

var _ blockchain.BlockStore = (*BlockStore)(nil)

// BlockStore is an append-only PostgreSQL implementation of blockchain.BlockStore (Section 11.1).
// Raw block bytes are persisted as BYTEA without JSONB reformatting to guarantee exact hash fidelity.
type BlockStore struct {
	pool *pgxpool.Pool
}

// NewBlockStore creates a PostgreSQL BlockStore backed by pool.
func NewBlockStore(pool *pgxpool.Pool) *BlockStore {
	return &BlockStore{pool: pool}
}

// Append stores block inside a transaction after verifying height == head + 1.
func (s *BlockStore) Append(ctx context.Context, block blockchain.Block) error {
	block.Normalize()
	raw, err := json.Marshal(block)
	if err != nil {
		return fmt.Errorf("marshal block %d: %w", block.Height, err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin append tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, "LOCK TABLE blocks IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return fmt.Errorf("lock blocks table: %w", err)
	}

	var maxHeight int64
	if err := tx.QueryRow(ctx, "SELECT COALESCE(MAX(height), -1) FROM blocks").Scan(&maxHeight); err != nil {
		return fmt.Errorf("query max block height: %w", err)
	}

	expectedHeight := uint64(maxHeight + 1)
	if block.Height != expectedHeight {
		return fmt.Errorf("%w: got %d want %d", blockchain.ErrInvalidHeight, block.Height, expectedHeight)
	}

	const insertSQL = `
		INSERT INTO blocks (height, hash, prev_hash, timestamp_ms, proposer, tx_count, raw)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err = tx.Exec(
		ctx,
		insertSQL,
		int64(block.Height),
		block.Hash,
		block.PrevHash,
		block.TimestampMs,
		block.Proposer,
		len(block.Transactions),
		raw,
	)
	if err != nil {
		return fmt.Errorf("insert block %d: %w", block.Height, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit append block %d: %w", block.Height, err)
	}
	return nil
}

// Head returns the highest block in the blocks table, or (Block{}, false, nil) if empty.
func (s *BlockStore) Head(ctx context.Context) (blockchain.Block, bool, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, "SELECT raw FROM blocks ORDER BY height DESC LIMIT 1").Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return blockchain.Block{}, false, nil
		}
		return blockchain.Block{}, false, fmt.Errorf("query head block: %w", err)
	}

	blk, err := decodeRawBlock(raw)
	if err != nil {
		return blockchain.Block{}, false, err
	}
	return blk, true, nil
}

// GetByHeight returns the block stored at height.
func (s *BlockStore) GetByHeight(ctx context.Context, height uint64) (blockchain.Block, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, "SELECT raw FROM blocks WHERE height = $1", int64(height)).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return blockchain.Block{}, fmt.Errorf("%w: height %d", blockchain.ErrBlockNotFound, height)
		}
		return blockchain.Block{}, fmt.Errorf("query block %d: %w", height, err)
	}

	return decodeRawBlock(raw)
}

// Range returns up to limit blocks ordered by ascending height starting at from.
func (s *BlockStore) Range(ctx context.Context, from uint64, limit int) ([]blockchain.Block, error) {
	if limit <= 0 {
		return []blockchain.Block{}, nil
	}

	rows, err := s.pool.Query(
		ctx,
		"SELECT raw FROM blocks WHERE height >= $1 ORDER BY height ASC LIMIT $2",
		int64(from),
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query blocks range from %d: %w", from, err)
	}
	defer rows.Close()

	blocks := make([]blockchain.Block, 0, limit)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("scan block row: %w", err)
		}
		blk, err := decodeRawBlock(raw)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, blk)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate block rows: %w", err)
	}
	return blocks, nil
}

func decodeRawBlock(raw []byte) (blockchain.Block, error) {
	var blk blockchain.Block
	if err := json.Unmarshal(raw, &blk); err != nil {
		return blockchain.Block{}, fmt.Errorf("unmarshal block raw bytes: %w", err)
	}
	blk.Normalize()
	return blk, nil
}
