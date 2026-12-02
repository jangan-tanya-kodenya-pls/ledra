package blockchain

import (
	"crypto/ed25519"
	"fmt"
	"strings"
)

const (
	txMaxAgeMs    int64 = 10 * 60 * 1000
	txMaxFutureMs int64 = 30 * 1000
)

// ValidationMode determines timestamp and quorum checks for block validation (Section 8.7).
type ValidationMode int

const (
	// ValidatePropose validates a live proposal before follower votes are collected.
	ValidatePropose ValidationMode = iota
	// ValidateCommit validates a live committed block including quorum signatures.
	ValidateCommit
	// ValidateReplay validates historical blocks during replay, sync, or verification.
	ValidateReplay
)

// Validator verifies transactions and blocks according to Sections 8.5 and 8.7.
type Validator struct {
	genesis *Genesis
	set     *ValidatorSet
}

// NewValidator constructs a Validator bound to genesis and the (on-chain) validator set.
func NewValidator(genesis *Genesis, set *ValidatorSet) *Validator {
	return &Validator{
		genesis: genesis,
		set:     set,
	}
}

// ValidateTxStateless validates an incoming transaction at submission time (Section 8.5).
func (v *Validator) ValidateTxStateless(
	tx Transaction,
	nowMs int64,
	hasTx func(hash string) bool,
	hasNonce func(signer, nonce string) bool,
) error {
	if err := v.validateTxBase(tx); err != nil {
		return err
	}
	if tx.TimestampMs < nowMs-txMaxAgeMs {
		return NewCodedError(ErrCodeTxExpired, "transaction timestamp is older than 10 minutes")
	}
	if tx.TimestampMs > nowMs+txMaxFutureMs {
		return NewCodedError(ErrCodeTxFuture, "transaction timestamp is more than 30 seconds in the future")
	}
	if hasTx != nil && hasTx(tx.Hash) {
		return NewCodedError(ErrCodeDuplicateTx, "transaction hash already exists")
	}
	if hasNonce != nil && hasNonce(tx.Signer, tx.Nonce) {
		return NewCodedError(ErrCodeDuplicateNonce, "signer nonce already used")
	}
	return nil
}

// ValidateBlock validates block against head according to Section 8.7.
// On success it returns the Executor commit function so the caller can commit state
// strictly after persisting the block.
func (v *Validator) ValidateBlock(
	block Block,
	head Block,
	mode ValidationMode,
	nowMs int64,
	hasTx func(hash string) bool,
	hasNonce func(signer, nonce string) bool,
	executor Executor,
) (func(), error) {
	// 1. chain_id matches.
	if block.ChainID != v.genesis.ChainID {
		return nil, fmt.Errorf("chain_id mismatch: got %q want %q", block.ChainID, v.genesis.ChainID)
	}

	// 2. height == head.height + 1.
	if block.Height != head.Height+1 {
		return nil, fmt.Errorf("%w: got %d want %d", ErrInvalidHeight, block.Height, head.Height+1)
	}

	// 3. prev_hash == head.hash.
	if block.PrevHash != head.Hash {
		return nil, fmt.Errorf("prev_hash mismatch at height %d: got %q want %q", block.Height, block.PrevHash, head.Hash)
	}

	// 4. timestamp_ms > head.timestamp_ms; live modes also enforce <= now + 30s.
	if block.TimestampMs <= head.TimestampMs {
		return nil, fmt.Errorf("block timestamp %d must be greater than head timestamp %d", block.TimestampMs, head.TimestampMs)
	}
	if (mode == ValidatePropose || mode == ValidateCommit) && block.TimestampMs > nowMs+txMaxFutureMs {
		return nil, fmt.Errorf("block timestamp %d is too far in the future", block.TimestampMs)
	}

	// 5. proposer is a current validator. Which validator's turn it is only matters for liveness;
	// safety comes from quorum votes plus the one-vote-per-height lock in Consensus.
	if !v.set.IsMember(block.Proposer) {
		return nil, fmt.Errorf("proposer %q is not a current validator", block.Proposer)
	}

	if len(block.Transactions) == 0 {
		return nil, fmt.Errorf("block at height %d must not be empty", block.Height)
	}
	if len(block.Receipts) != len(block.Transactions) {
		return nil, fmt.Errorf("receipt count %d does not match transaction count %d", len(block.Receipts), len(block.Transactions))
	}

	// 6. Validate each transaction (including intra-block duplicate detection).
	seenTx := make(map[string]struct{}, len(block.Transactions))
	seenNonce := make(map[string]struct{}, len(block.Transactions))
	for i, tx := range block.Transactions {
		if err := v.validateTxBase(tx); err != nil {
			return nil, fmt.Errorf("tx[%d]: %w", i, err)
		}
		if tx.TimestampMs > block.TimestampMs+txMaxFutureMs {
			return nil, fmt.Errorf("tx[%d]: timestamp %d exceeds block timestamp %d + 30s", i, tx.TimestampMs, block.TimestampMs)
		}
		if _, dup := seenTx[tx.Hash]; dup {
			return nil, fmt.Errorf("tx[%d]: %w", i, NewCodedError(ErrCodeDuplicateTx, "duplicate tx hash in block"))
		}
		if hasTx != nil && hasTx(tx.Hash) {
			return nil, fmt.Errorf("tx[%d]: %w", i, NewCodedError(ErrCodeDuplicateTx, "duplicate tx hash in chain"))
		}
		nKey := nonceKey(tx.Signer, tx.Nonce)
		if _, dup := seenNonce[nKey]; dup {
			return nil, fmt.Errorf("tx[%d]: %w", i, NewCodedError(ErrCodeDuplicateNonce, "duplicate nonce in block"))
		}
		if hasNonce != nil && hasNonce(tx.Signer, tx.Nonce) {
			return nil, fmt.Errorf("tx[%d]: %w", i, NewCodedError(ErrCodeDuplicateNonce, "duplicate nonce in chain"))
		}
		seenTx[tx.Hash] = struct{}{}
		seenNonce[nKey] = struct{}{}
	}

	// 7. tx_root matches.
	expectedTxRoot, err := ComputeTxRoot(block.Transactions)
	if err != nil {
		return nil, fmt.Errorf("compute tx_root: %w", err)
	}
	if block.TxRoot != expectedTxRoot {
		return nil, fmt.Errorf("tx_root mismatch at height %d: got %q want %q", block.Height, block.TxRoot, expectedTxRoot)
	}

	// 8. Re-execute transactions and verify receipts + receipt_root.
	if executor == nil {
		return nil, fmt.Errorf("executor is nil")
	}
	computedReceipts, commitFn, err := executor.Execute(block.Transactions, block.TimestampMs)
	if err != nil {
		return nil, fmt.Errorf("execute transactions: %w", err)
	}
	if len(computedReceipts) != len(block.Receipts) {
		return nil, fmt.Errorf("re-executed receipt count %d != block receipt count %d", len(computedReceipts), len(block.Receipts))
	}
	for i := range computedReceipts {
		if !computedReceipts[i].Equal(block.Receipts[i]) {
			return nil, fmt.Errorf("receipt[%d] mismatch at height %d", i, block.Height)
		}
	}
	expectedReceiptRoot, err := ComputeReceiptRoot(block.Receipts)
	if err != nil {
		return nil, fmt.Errorf("compute receipt_root: %w", err)
	}
	if block.ReceiptRoot != expectedReceiptRoot {
		return nil, fmt.Errorf("receipt_root mismatch at height %d: got %q want %q", block.Height, block.ReceiptRoot, expectedReceiptRoot)
	}

	// 9. block.hash matches header hash.
	expectedHash := HashBlockHeader(block)
	if block.Hash != expectedHash {
		return nil, fmt.Errorf("block hash mismatch at height %d: got %q want %q", block.Height, block.Hash, expectedHash)
	}

	// 10. Quorum signatures check for commit/sync/replay/verify.
	if mode == ValidateCommit || mode == ValidateReplay {
		if err := v.ValidateQuorumVotes(block.Hash, block.Signatures); err != nil {
			return nil, fmt.Errorf("height %d: %w", block.Height, err)
		}
	}

	return commitFn, nil
}

// ValidateQuorumVotes checks that votes contain >= quorum valid signatures from distinct validators.
func (v *Validator) ValidateQuorumVotes(blockHash string, votes []Vote) error {
	validValidators := make(map[string]struct{}, len(votes))
	for _, vote := range votes {
		if vote.BlockHash != blockHash {
			return fmt.Errorf("vote from %q references hash %q, want %q", vote.ValidatorID, vote.BlockHash, blockHash)
		}
		pub, ok := v.set.MemberKey(vote.ValidatorID)
		if !ok {
			return fmt.Errorf("vote from unknown validator %q", vote.ValidatorID)
		}
		if _, dup := validValidators[vote.ValidatorID]; dup {
			return fmt.Errorf("duplicate vote from validator %q", vote.ValidatorID)
		}
		if !VerifyHashSignature(pub, blockHash, vote.Signature) {
			return fmt.Errorf("invalid vote signature from validator %q", vote.ValidatorID)
		}
		validValidators[vote.ValidatorID] = struct{}{}
	}

	if quorum := v.set.Quorum(); len(validValidators) < quorum {
		return fmt.Errorf("insufficient quorum votes: got %d want >= %d", len(validValidators), quorum)
	}
	return nil
}

// ValidateVote verifies a single validator vote for blockHash.
func (v *Validator) ValidateVote(blockHash string, vote Vote) error {
	if vote.BlockHash != blockHash {
		return fmt.Errorf("vote block_hash mismatch: got %q want %q", vote.BlockHash, blockHash)
	}
	pub, ok := v.set.MemberKey(vote.ValidatorID)
	if !ok {
		return fmt.Errorf("unknown validator %q", vote.ValidatorID)
	}
	if !VerifyHashSignature(pub, blockHash, vote.Signature) {
		return fmt.Errorf("invalid signature from validator %q", vote.ValidatorID)
	}
	return nil
}

func (v *Validator) validateTxBase(tx Transaction) error {
	if tx.ChainID != v.genesis.ChainID {
		return NewCodedError(ErrCodeChainIDMismatch, "transaction chain_id does not match genesis")
	}
	pub, err := v.signerKey(tx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(tx.Nonce) == "" {
		return NewCodedError(ErrCodeInvalidPayload, "transaction nonce must not be empty")
	}
	if !IsCanonicalPayload(tx.Payload) {
		return NewCodedError(ErrCodeNonCanonicalPayload, "transaction payload must be canonical JSON")
	}
	expectedHash := HashTransaction(tx)
	if tx.Hash != expectedHash {
		return NewCodedError(ErrCodeHashMismatch, "transaction hash does not match computed hash")
	}
	if !VerifyHashSignature(pub, tx.Hash, tx.Signature) {
		return NewCodedError(ErrCodeBadSignature, "transaction signature verification failed")
	}
	return nil
}

// signerKey resolves the verification key: join requests are self-signed by the key in their payload,
// validator votes use the append-only validator key registry, everything else uses genesis signers.
func (v *Validator) signerKey(tx Transaction) (ed25519.PublicKey, error) {
	switch tx.Type {
	case TxValidatorJoinRequested:
		if _, isSigner := v.genesis.SignerPubKey(tx.Signer); isSigner {
			return nil, NewCodedError(ErrCodeSignerNotAllowed, "validator id collides with a genesis signer")
		}
		_, pub, err := parseJoin(tx)
		if err != nil {
			return nil, NewCodedError(ErrCodeInvalidPayload, "invalid validator join request: "+err.Error())
		}
		return pub, nil
	case TxValidatorVote:
		if _, err := parseVote(tx); err != nil {
			return nil, NewCodedError(ErrCodeInvalidPayload, err.Error())
		}
		pub, ok := v.set.knownKey(tx.Signer)
		if !ok {
			return nil, NewCodedError(ErrCodeUnknownSigner, "vote signer is not a known validator")
		}
		return pub, nil
	}
	pub, ok := v.genesis.SignerPubKey(tx.Signer)
	if !ok {
		return nil, NewCodedError(ErrCodeUnknownSigner, "transaction signer is not registered in genesis")
	}
	if !v.genesis.IsTxTypeAllowed(tx.Signer, tx.Type) {
		return nil, NewCodedError(ErrCodeSignerNotAllowed, "signer is not allowed to submit this transaction type")
	}
	return pub, nil
}

func nonceKey(signer, nonce string) string {
	return signer + "\x00" + nonce
}
