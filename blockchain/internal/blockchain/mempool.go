package blockchain

import "sync"

const defaultMaxMempoolSize = 10_000

// Mempool is a thread-safe FIFO pending transaction pool with hash and nonce deduplication.
type Mempool struct {
	mu      sync.RWMutex
	maxSize int
	order   []string
	byHash  map[string]Transaction
	byNonce map[string]string
}

// NewMempool constructs a Mempool with maxSize capacity (defaults to 10,000 when <= 0).
func NewMempool(maxSize int) *Mempool {
	if maxSize <= 0 {
		maxSize = defaultMaxMempoolSize
	}
	return &Mempool{
		maxSize: maxSize,
		order:   []string{},
		byHash:  map[string]Transaction{},
		byNonce: map[string]string{},
	}
}

// Add inserts tx into the mempool if capacity allows and hash/nonce are unique.
func (m *Mempool) Add(tx Transaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.byHash[tx.Hash]; exists {
		return NewCodedError(ErrCodeDuplicateTx, "transaction already in mempool")
	}
	nKey := nonceKey(tx.Signer, tx.Nonce)
	if _, exists := m.byNonce[nKey]; exists {
		return NewCodedError(ErrCodeDuplicateNonce, "signer nonce already in mempool")
	}
	if len(m.byHash) >= m.maxSize {
		return NewCodedError(ErrCodeMempoolFull, "mempool capacity exceeded")
	}

	m.order = append(m.order, tx.Hash)
	m.byHash[tx.Hash] = tx
	m.byNonce[nKey] = tx.Hash
	return nil
}

// Peek returns up to limit pending transactions in FIFO order without removing them.
func (m *Mempool) Peek(limit int) []Transaction {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if limit <= 0 || len(m.order) == 0 {
		return []Transaction{}
	}

	n := len(m.order)
	if limit < n {
		n = limit
	}
	out := make([]Transaction, 0, n)
	for i := range n {
		if tx, ok := m.byHash[m.order[i]]; ok {
			out = append(out, tx)
		}
	}
	return out
}

// Remove deletes committed transactions from the mempool.
func (m *Mempool) Remove(txs []Transaction) {
	if len(txs) == 0 {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	removeSet := make(map[string]struct{}, len(txs))
	for _, tx := range txs {
		removeSet[tx.Hash] = struct{}{}
		delete(m.byHash, tx.Hash)
		delete(m.byNonce, nonceKey(tx.Signer, tx.Nonce))
	}

	kept := make([]string, 0, len(m.order))
	for _, h := range m.order {
		if _, drop := removeSet[h]; !drop {
			kept = append(kept, h)
		}
	}
	m.order = kept
}

// Prune removes any transaction for which shouldDrop returns true.
func (m *Mempool) Prune(shouldDrop func(tx Transaction) bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	kept := make([]string, 0, len(m.order))
	for _, h := range m.order {
		tx, ok := m.byHash[h]
		if !ok {
			continue
		}
		if shouldDrop(tx) {
			delete(m.byHash, h)
			delete(m.byNonce, nonceKey(tx.Signer, tx.Nonce))
			continue
		}
		kept = append(kept, h)
	}
	m.order = kept
}

// HasTx reports whether hash is currently pending in the mempool.
func (m *Mempool) HasTx(hash string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.byHash[hash]
	return ok
}

// HasNonce reports whether (signer, nonce) is currently pending in the mempool.
func (m *Mempool) HasNonce(signer, nonce string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.byNonce[nonceKey(signer, nonce)]
	return ok
}

// Get returns a pending transaction by hash.
func (m *Mempool) Get(hash string) (Transaction, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	tx, ok := m.byHash[hash]
	return tx, ok
}

// Len returns the number of pending transactions in the mempool.
func (m *Mempool) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.byHash)
}
