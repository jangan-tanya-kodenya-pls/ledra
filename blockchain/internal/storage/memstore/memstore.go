package memstore

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"golang-blockchain/internal/blockchain"
)

var _ blockchain.BlockStore = (*Store)(nil)

// Store is an append-only in-memory BlockStore for unit and in-process tests.
// It serializes blocks to JSON bytes on Append and unmarshals on read so tests
// exercise full byte-level roundtrip fidelity.
type Store struct {
	mu     sync.RWMutex
	blocks [][]byte
}

// New creates an empty append-only in-memory Store.
func New() *Store {
	return &Store{
		blocks: [][]byte{},
	}
}

// Append persists block only if its height matches the next sequential height.
func (s *Store) Append(ctx context.Context, block blockchain.Block) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	raw, err := json.Marshal(block)
	if err != nil {
		return fmt.Errorf("marshal block %d: %w", block.Height, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	expectedHeight := uint64(len(s.blocks))
	if block.Height != expectedHeight {
		return fmt.Errorf("%w: got %d want %d", blockchain.ErrInvalidHeight, block.Height, expectedHeight)
	}

	s.blocks = append(s.blocks, raw)
	return nil
}

// Head returns the highest stored block, or (Block{}, false, nil) if the store is empty.
func (s *Store) Head(ctx context.Context) (blockchain.Block, bool, error) {
	if err := ctx.Err(); err != nil {
		return blockchain.Block{}, false, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.blocks) == 0 {
		return blockchain.Block{}, false, nil
	}

	blk, err := decodeBlock(s.blocks[len(s.blocks)-1])
	if err != nil {
		return blockchain.Block{}, false, err
	}
	return blk, true, nil
}

// GetByHeight returns the block stored at height.
func (s *Store) GetByHeight(ctx context.Context, height uint64) (blockchain.Block, error) {
	if err := ctx.Err(); err != nil {
		return blockchain.Block{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if height >= uint64(len(s.blocks)) {
		return blockchain.Block{}, fmt.Errorf("%w: height %d", blockchain.ErrBlockNotFound, height)
	}

	return decodeBlock(s.blocks[height])
}

// Range returns up to limit blocks starting at from (inclusive).
func (s *Store) Range(ctx context.Context, from uint64, limit int) ([]blockchain.Block, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		return []blockchain.Block{}, nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	total := uint64(len(s.blocks))
	if from >= total {
		return []blockchain.Block{}, nil
	}

	end := from + uint64(limit)
	if end > total {
		end = total
	}

	out := make([]blockchain.Block, 0, end-from)
	for h := from; h < end; h++ {
		blk, err := decodeBlock(s.blocks[h])
		if err != nil {
			return nil, fmt.Errorf("decode height %d: %w", h, err)
		}
		out = append(out, blk)
	}
	return out, nil
}

func decodeBlock(raw []byte) (blockchain.Block, error) {
	var blk blockchain.Block
	if err := json.Unmarshal(raw, &blk); err != nil {
		return blockchain.Block{}, fmt.Errorf("unmarshal block: %w", err)
	}
	blk.Normalize()
	return blk, nil
}
