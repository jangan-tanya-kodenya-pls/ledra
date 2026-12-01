package blockchain

import (
	"slices"
	"strings"
)

// Vote is a validator's Ed25519 signature approving a proposed block hash (Section 8.2).
type Vote struct {
	ValidatorID string `json:"validator_id"`
	BlockHash   string `json:"block_hash"`
	Signature   string `json:"signature"`
}

// Block is an immutable block in the permissioned ledger (Section 8.2).
type Block struct {
	ChainID      string        `json:"chain_id"`
	Height       uint64        `json:"height"`
	PrevHash     string        `json:"prev_hash"`
	TimestampMs  int64         `json:"timestamp_ms"`
	TxRoot       string        `json:"tx_root"`
	ReceiptRoot  string        `json:"receipt_root"`
	Proposer     string        `json:"proposer"`
	Hash         string        `json:"hash"`
	Transactions []Transaction `json:"transactions"`
	Receipts     []Receipt     `json:"receipts"`
	Signatures   []Vote        `json:"signatures"`
}

// SortVotes returns a sorted copy of votes ordered by ValidatorID.
func SortVotes(votes []Vote) []Vote {
	sorted := make([]Vote, len(votes))
	copy(sorted, votes)
	slices.SortFunc(sorted, func(a, b Vote) int {
		return strings.Compare(a.ValidatorID, b.ValidatorID)
	})
	return sorted
}

// Normalize ensures non-nil slices on Block and its Receipts.
func (b *Block) Normalize() {
	if b.Transactions == nil {
		b.Transactions = []Transaction{}
	}
	if b.Receipts == nil {
		b.Receipts = []Receipt{}
	}
	for i := range b.Receipts {
		if b.Receipts[i].Codes == nil {
			b.Receipts[i].Codes = []string{}
		}
	}
	if b.Signatures == nil {
		b.Signatures = []Vote{}
	}
}
