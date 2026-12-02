package blockchain

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

// TxLocation locates a committed transaction and its receipt inside a block.
type TxLocation struct {
	BlockHeight uint64      `json:"block_height"`
	TxIndex     int         `json:"tx_index"`
	Tx          Transaction `json:"tx"`
	Receipt     Receipt     `json:"receipt"`
}

// VerifyResult reports the outcome of a full chain verification from Store (Section 12.4).
type VerifyResult struct {
	Valid              bool    `json:"valid"`
	Height             uint64  `json:"height"`
	FirstInvalidHeight *uint64 `json:"first_invalid_height"`
	Error              string  `json:"error,omitempty"`
}

// Chain manages the validated append-only blockchain, in-memory indexes, and state commits.
type Chain struct {
	genesis    *Genesis
	store      BlockStore
	executor   Executor
	validator  *Validator
	validators *ValidatorSet

	mu             sync.RWMutex
	initialized    bool
	head           Block
	txIndex        map[string]TxLocation
	nonces         map[string]struct{}
	projectTxs     map[string][]TxLocation
	paymentProject map[string]string
	rejections     []TxLocation
	digests        [][32]byte // digests[height] = sha256 of the block as validated; catches store tampering on read
}

// NewChain constructs a Chain using genesis, store, and the smart contract executor.
// Governance transactions are routed to the chain's on-chain validator set.
func NewChain(genesis *Genesis, store BlockStore, executor Executor) *Chain {
	set := NewValidatorSet(genesis)
	return &Chain{
		genesis:        genesis,
		store:          store,
		executor:       &governanceExecutor{inner: executor, set: set},
		validator:      NewValidator(genesis, set),
		validators:     set,
		txIndex:        map[string]TxLocation{},
		nonces:         map[string]struct{}{},
		projectTxs:     map[string][]TxLocation{},
		paymentProject: map[string]string{},
		rejections:     []TxLocation{},
	}
}

// Genesis returns the chain's genesis definition.
func (c *Chain) Genesis() *Genesis {
	return c.genesis
}

// Validators returns the current on-chain validator set.
func (c *Chain) Validators() *ValidatorSet {
	return c.validators
}

// Validator returns the chain's transaction and block validator.
func (c *Chain) Validator() *Validator {
	return c.validator
}

// Init initializes the chain from Store: creates genesis if empty, or verifies genesis and replays all blocks (Section 8.9).
func (c *Chain) Init(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	expectedGenesis, err := c.genesis.BuildGenesisBlock()
	if err != nil {
		return fmt.Errorf("build genesis block: %w", err)
	}

	head, exists, err := c.store.Head(ctx)
	if err != nil {
		return fmt.Errorf("load chain head: %w", err)
	}

	if !exists {
		if err := c.store.Append(ctx, expectedGenesis); err != nil {
			return fmt.Errorf("append genesis block: %w", err)
		}
		c.indexBlockLocked(expectedGenesis)
		c.head = expectedGenesis
		c.initialized = true
		return nil
	}

	block0, err := c.store.GetByHeight(ctx, 0)
	if err != nil {
		return fmt.Errorf("load genesis block from store: %w", err)
	}
	if err := verifyGenesisBlock(block0, expectedGenesis); err != nil {
		return fmt.Errorf("height 0: %w", err)
	}

	c.indexBlockLocked(block0)
	c.head = block0
	for h := uint64(1); h <= head.Height; h++ {
		blk, err := c.store.GetByHeight(ctx, h)
		if err != nil {
			return fmt.Errorf("replay height %d: %w", h, err)
		}
		blk.Normalize()
		commitFn, err := c.validator.ValidateBlock(
			blk,
			c.head,
			ValidateReplay,
			0,
			c.hasTxLocked,
			c.hasNonceLocked,
			c.executor,
		)
		if err != nil {
			return fmt.Errorf("replay failed at height %d: %w", h, err)
		}
		commitFn()
		c.indexBlockLocked(blk)
		c.head = blk
	}

	c.initialized = true
	return nil
}

// Head returns the current committed head block.
func (c *Chain) Head() Block {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.head
}

// HasTx reports whether a transaction hash is already committed on chain.
func (c *Chain) HasTx(hash string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.hasTxLocked(hash)
}

// HasNonce reports whether (signer, nonce) is already committed on chain.
func (c *Chain) HasNonce(signer, nonce string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.hasNonceLocked(signer, nonce)
}

// GetTx returns a committed transaction and its receipt by hash.
func (c *Chain) GetTx(hash string) (TxLocation, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	loc, ok := c.txIndex[hash]
	return loc, ok
}

// ProjectTxs returns all committed transactions (including REJECTED) associated with projectID.
func (c *Chain) ProjectTxs(projectID string) []TxLocation {
	c.mu.RLock()
	defer c.mu.RUnlock()
	src := c.projectTxs[projectID]
	out := make([]TxLocation, len(src))
	copy(out, src)
	return out
}

// Rejections returns all REJECTED transactions, optionally filtered by projectID.
func (c *Chain) Rejections(projectID string) []TxLocation {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if projectID == "" {
		out := make([]TxLocation, len(c.rejections))
		copy(out, c.rejections)
		return out
	}

	src := c.projectTxs[projectID]
	out := make([]TxLocation, 0)
	for _, loc := range src {
		if loc.Receipt.Status == ReceiptRejected {
			out = append(out, loc)
		}
	}
	return out
}

// GetBlock returns the block at height from Store, failing with ErrBlockTampered if it differs from the validated block.
func (c *Chain) GetBlock(ctx context.Context, height uint64) (Block, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	blk, err := c.store.GetByHeight(ctx, height)
	if err != nil {
		return Block{}, err
	}
	return c.checkStoredLocked(blk, height)
}

// RangeBlocks returns up to limit blocks starting at from, failing with ErrBlockTampered on any altered block.
func (c *Chain) RangeBlocks(ctx context.Context, from uint64, limit int) ([]Block, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	blocks, err := c.store.Range(ctx, from, limit)
	if err != nil {
		return nil, err
	}
	for i := range blocks {
		if blocks[i], err = c.checkStoredLocked(blocks[i], from+uint64(i)); err != nil {
			return nil, err
		}
	}
	return blocks, nil
}

func (c *Chain) checkStoredLocked(blk Block, height uint64) (Block, error) {
	blk.Normalize()
	if height >= uint64(len(c.digests)) || blockDigest(blk) != c.digests[height] {
		return Block{}, fmt.Errorf("%w: height %d", ErrBlockTampered, height)
	}
	return blk, nil
}

// blockDigest hashes the full serialized block (header, txs, receipts, votes).
func blockDigest(blk Block) [32]byte {
	raw, err := json.Marshal(blk)
	if err != nil {
		return [32]byte{} // never matches a real digest, so the read fails as tampered
	}
	return sha256.Sum256(raw)
}

// BuildCandidateBlock executes txs on a cloned state and constructs an unsigned proposed block.
func (c *Chain) BuildCandidateBlock(txs []Transaction, proposer string, nowMs int64) (Block, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.initialized {
		return Block{}, ErrEmptyChain
	}
	if len(txs) == 0 {
		return Block{}, errors.New("cannot build empty block")
	}

	blockTimeMs := nowMs
	if blockTimeMs <= c.head.TimestampMs {
		blockTimeMs = c.head.TimestampMs + 1
	}

	receipts, _, err := c.executor.Execute(txs, blockTimeMs)
	if err != nil {
		return Block{}, fmt.Errorf("execute candidate txs: %w", err)
	}

	txRoot, err := ComputeTxRoot(txs)
	if err != nil {
		return Block{}, fmt.Errorf("compute candidate tx_root: %w", err)
	}
	receiptRoot, err := ComputeReceiptRoot(receipts)
	if err != nil {
		return Block{}, fmt.Errorf("compute candidate receipt_root: %w", err)
	}

	txCopy := make([]Transaction, len(txs))
	copy(txCopy, txs)

	block := Block{
		ChainID:      c.genesis.ChainID,
		Height:       c.head.Height + 1,
		PrevHash:     c.head.Hash,
		TimestampMs:  blockTimeMs,
		TxRoot:       txRoot,
		ReceiptRoot:  receiptRoot,
		Proposer:     proposer,
		Transactions: txCopy,
		Receipts:     receipts,
		Signatures:   []Vote{},
	}
	block.Normalize()
	block.Hash = HashBlockHeader(block)
	return block, nil
}

// ValidateProposal validates a live proposed block without modifying committed state.
func (c *Chain) ValidateProposal(block Block, nowMs int64) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.initialized {
		return ErrEmptyChain
	}
	block.Normalize()
	_, err := c.validator.ValidateBlock(
		block,
		c.head,
		ValidatePropose,
		nowMs,
		c.hasTxLocked,
		c.hasNonceLocked,
		c.executor,
	)
	return err
}

// CommitBlock validates block (including quorum), appends to Store, and then commits state and indexes.
func (c *Chain) CommitBlock(ctx context.Context, block Block, mode ValidationMode, nowMs int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.initialized {
		return ErrEmptyChain
	}

	block.Normalize()
	block.Signatures = SortVotes(block.Signatures)

	commitFn, err := c.validator.ValidateBlock(
		block,
		c.head,
		mode,
		nowMs,
		c.hasTxLocked,
		c.hasNonceLocked,
		c.executor,
	)
	if err != nil {
		return err
	}

	// Invariant #5: persist to Store with quorum BEFORE mutating committed state.
	if err := c.store.Append(ctx, block); err != nil {
		return fmt.Errorf("append block %d to store: %w", block.Height, err)
	}

	commitFn()
	c.indexBlockLocked(block)
	c.head = block
	return nil
}

// VerifyFromStore reads every block directly from Store and runs full cryptographic + execution verification (Section 12.4).
func (c *Chain) VerifyFromStore(ctx context.Context, newExecutor func() Executor) VerifyResult {
	expectedGenesis, err := c.genesis.BuildGenesisBlock()
	if err != nil {
		zero := uint64(0)
		return VerifyResult{
			Valid:              false,
			Height:             0,
			FirstInvalidHeight: &zero,
			Error:              fmt.Sprintf("build expected genesis: %v", err),
		}
	}

	head, exists, err := c.store.Head(ctx)
	if err != nil {
		zero := uint64(0)
		return VerifyResult{
			Valid:              false,
			Height:             0,
			FirstInvalidHeight: &zero,
			Error:              fmt.Sprintf("load store head: %v", err),
		}
	}
	if !exists {
		zero := uint64(0)
		return VerifyResult{
			Valid:              false,
			Height:             0,
			FirstInvalidHeight: &zero,
			Error:              ErrEmptyChain.Error(),
		}
	}

	block0, err := c.store.GetByHeight(ctx, 0)
	if err != nil {
		zero := uint64(0)
		return VerifyResult{
			Valid:              false,
			Height:             head.Height,
			FirstInvalidHeight: &zero,
			Error:              fmt.Sprintf("load height 0: %v", err),
		}
	}
	if err := verifyGenesisBlock(block0, expectedGenesis); err != nil {
		zero := uint64(0)
		return VerifyResult{
			Valid:              false,
			Height:             head.Height,
			FirstInvalidHeight: &zero,
			Error:              err.Error(),
		}
	}

	// Independent validator set + executor so verification never touches live state.
	set := NewValidatorSet(c.genesis)
	validator := NewValidator(c.genesis, set)
	exec := &governanceExecutor{inner: newExecutor(), set: set}
	seenTx := map[string]struct{}{}
	seenNonce := map[string]struct{}{}
	prev := block0

	for h := uint64(1); h <= head.Height; h++ {
		blk, err := c.store.GetByHeight(ctx, h)
		if err != nil {
			badH := h
			return VerifyResult{
				Valid:              false,
				Height:             head.Height,
				FirstInvalidHeight: &badH,
				Error:              fmt.Sprintf("load height %d: %v", h, err),
			}
		}
		blk.Normalize()
		commitFn, err := validator.ValidateBlock(
			blk,
			prev,
			ValidateReplay,
			0,
			func(hash string) bool {
				_, ok := seenTx[hash]
				return ok
			},
			func(signer, nonce string) bool {
				_, ok := seenNonce[nonceKey(signer, nonce)]
				return ok
			},
			exec,
		)
		if err != nil {
			badH := h
			return VerifyResult{
				Valid:              false,
				Height:             head.Height,
				FirstInvalidHeight: &badH,
				Error:              err.Error(),
			}
		}
		commitFn()
		for _, tx := range blk.Transactions {
			seenTx[tx.Hash] = struct{}{}
			seenNonce[nonceKey(tx.Signer, tx.Nonce)] = struct{}{}
		}
		prev = blk
	}

	return VerifyResult{
		Valid:              true,
		Height:             head.Height,
		FirstInvalidHeight: nil,
	}
}

func (c *Chain) hasTxLocked(hash string) bool {
	_, ok := c.txIndex[hash]
	return ok
}

func (c *Chain) hasNonceLocked(signer, nonce string) bool {
	_, ok := c.nonces[nonceKey(signer, nonce)]
	return ok
}

func (c *Chain) indexBlockLocked(blk Block) {
	c.digests = append(c.digests, blockDigest(blk))
	for i, tx := range blk.Transactions {
		loc := TxLocation{
			BlockHeight: blk.Height,
			TxIndex:     i,
			Tx:          tx,
			Receipt:     blk.Receipts[i],
		}
		c.txIndex[tx.Hash] = loc
		c.nonces[nonceKey(tx.Signer, tx.Nonce)] = struct{}{}

		if loc.Receipt.Status == ReceiptRejected {
			c.rejections = append(c.rejections, loc)
		}

		projectID := c.extractProjectIDLocked(tx)
		if projectID != "" {
			c.projectTxs[projectID] = append(c.projectTxs[projectID], loc)
		}
	}
}

func (c *Chain) extractProjectIDLocked(tx Transaction) string {
	var fields struct {
		ProjectID string `json:"project_id"`
		PaymentID string `json:"payment_id"`
	}
	if err := json.Unmarshal(tx.Payload, &fields); err != nil {
		return ""
	}
	if fields.ProjectID != "" {
		if tx.Type == TxDisbursementRequested {
			c.paymentProject[tx.Hash] = fields.ProjectID
		}
		return fields.ProjectID
	}
	if fields.PaymentID != "" {
		return c.paymentProject[fields.PaymentID]
	}
	return ""
}

func verifyGenesisBlock(actual, expected Block) error {
	actual.Normalize()
	if actual.Height != 0 {
		return fmt.Errorf("%w: genesis height %d != 0", ErrGenesisMismatch, actual.Height)
	}
	if actual.ChainID != expected.ChainID ||
		actual.PrevHash != expected.PrevHash ||
		actual.TimestampMs != expected.TimestampMs ||
		actual.Proposer != expected.Proposer ||
		len(actual.Transactions) != len(expected.Transactions) ||
		len(actual.Receipts) != len(expected.Receipts) ||
		actual.TxRoot != expected.TxRoot ||
		actual.ReceiptRoot != expected.ReceiptRoot {
		return fmt.Errorf("%w: genesis fields differ from expected", ErrGenesisMismatch)
	}
	for i := range expected.Transactions {
		gotTx := actual.Transactions[i]
		wantTx := expected.Transactions[i]
		if gotTx.Hash != wantTx.Hash ||
			gotTx.Type != wantTx.Type ||
			gotTx.Signer != wantTx.Signer ||
			gotTx.Actor != wantTx.Actor ||
			gotTx.ActorRole != wantTx.ActorRole ||
			gotTx.Nonce != wantTx.Nonce ||
			gotTx.TimestampMs != wantTx.TimestampMs ||
			!bytes.Equal(gotTx.Payload, wantTx.Payload) ||
			HashTransaction(gotTx) != wantTx.Hash {
			return fmt.Errorf("%w: genesis tx[%d] modified", ErrGenesisMismatch, i)
		}
		if !actual.Receipts[i].Equal(expected.Receipts[i]) {
			return fmt.Errorf("%w: genesis receipt[%d] modified", ErrGenesisMismatch, i)
		}
	}
	if txRoot, err := ComputeTxRoot(actual.Transactions); err != nil || txRoot != expected.TxRoot {
		return fmt.Errorf("%w: genesis tx_root mismatch", ErrGenesisMismatch)
	}
	if receiptRoot, err := ComputeReceiptRoot(actual.Receipts); err != nil || receiptRoot != expected.ReceiptRoot {
		return fmt.Errorf("%w: genesis receipt_root mismatch", ErrGenesisMismatch)
	}
	recomputed := HashBlockHeader(actual)
	if actual.Hash != expected.Hash || recomputed != expected.Hash {
		return fmt.Errorf("%w: got %q want %q", ErrGenesisMismatch, actual.Hash, expected.Hash)
	}
	return nil
}
