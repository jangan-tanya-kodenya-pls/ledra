package smartcontract

import (
	"sync"

	"golang-blockchain/internal/blockchain"
)

var _ blockchain.Executor = (*Engine)(nil)

// Engine is the deterministic smart contract execution engine implementing blockchain.Executor (Section 9).
type Engine struct {
	mu    sync.RWMutex
	state *WorldState
}

// NewEngine creates an Engine with an empty initial WorldState.
func NewEngine() *Engine {
	return &Engine{
		state: NewWorldState(),
	}
}

// Execute runs txs sequentially against a deep-cloned WorldState without mutating committed state.
// Calling commit() promotes the resulting WorldState to committed state.
func (e *Engine) Execute(txs []blockchain.Transaction, blockTimeMs int64) ([]blockchain.Receipt, func(), error) {
	e.mu.RLock()
	next := e.state.Clone()
	e.mu.RUnlock()

	next.BlockHeight++
	receipts := make([]blockchain.Receipt, len(txs))
	for i, tx := range txs {
		receipts[i] = applyTx(next, tx, blockTimeMs, next.BlockHeight)
	}

	commit := func() {
		e.mu.Lock()
		e.state = next
		e.mu.Unlock()
	}

	return receipts, commit, nil
}

// Simulate executes a single transaction against a deep clone of committed state without committing.
func (e *Engine) Simulate(tx blockchain.Transaction, blockTimeMs int64) blockchain.Receipt {
	e.mu.RLock()
	next := e.state.Clone()
	e.mu.RUnlock()

	return applyTx(next, tx, blockTimeMs, next.BlockHeight+1)
}

// Snapshot returns a safe deep copy of the committed WorldState.
func (e *Engine) Snapshot() *WorldState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.state.Clone()
}
