package blockchain

import "context"

// Executor runs smart contract transactions against a cloned committed world state (Section 9.1).
// commit() is invoked only after the block is durably stored with quorum.
type Executor interface {
	Execute(txs []Transaction, blockTimeMs int64) (receipts []Receipt, commit func(), err error)
}

// BlockStore provides append-only persistence for blocks (Section 11.1).
type BlockStore interface {
	Append(ctx context.Context, block Block) error
	Head(ctx context.Context) (Block, bool, error)
	GetByHeight(ctx context.Context, height uint64) (Block, error)
	Range(ctx context.Context, from uint64, limit int) ([]Block, error)
}
