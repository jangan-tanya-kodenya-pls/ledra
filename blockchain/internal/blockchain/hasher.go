package blockchain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// HashBytes computes the lowercase hex SHA-256 digest of data.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// DecodeHash validates a 64-character lowercase hex SHA-256 string and returns its 32 bytes.
func DecodeHash(h string) ([]byte, error) {
	if len(h) != 64 {
		return nil, fmt.Errorf("invalid hash length %d: want 64", len(h))
	}
	if strings.ToLower(h) != h {
		return nil, errors.New("hash must be lowercase hex")
	}
	raw, err := hex.DecodeString(h)
	if err != nil {
		return nil, fmt.Errorf("decode hash hex: %w", err)
	}
	return raw, nil
}

// IsValidHash reports whether h is a valid 64-character lowercase hex SHA-256 digest.
func IsValidHash(h string) bool {
	_, err := DecodeHash(h)
	return err == nil
}

// IsCanonicalPayload verifies that payload is valid JSON and byte-identical to json.Marshal(payload).
func IsCanonicalPayload(payload json.RawMessage) bool {
	if len(payload) == 0 || !json.Valid(payload) {
		return false
	}
	marshaled, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	return bytes.Equal(marshaled, payload)
}

// HashTransaction computes tx.Hash per Section 8.3.
func HashTransaction(tx Transaction) string {
	var b bytes.Buffer
	b.Grow(len(tx.ChainID) + len(tx.Type) + len(tx.Signer) + len(tx.Actor) + len(tx.ActorRole) + len(tx.Nonce) + len(tx.Payload) + 32)
	b.WriteString(tx.ChainID)
	b.WriteByte('\n')
	b.WriteString(tx.Type)
	b.WriteByte('\n')
	b.WriteString(tx.Signer)
	b.WriteByte('\n')
	b.WriteString(tx.Actor)
	b.WriteByte('\n')
	b.WriteString(tx.ActorRole)
	b.WriteByte('\n')
	b.WriteString(tx.Nonce)
	b.WriteByte('\n')
	b.WriteString(strconv.FormatInt(tx.TimestampMs, 10))
	b.WriteByte('\n')
	b.Write(tx.Payload)
	return HashBytes(b.Bytes())
}

// ComputeTxRoot computes TxRoot = H(raw(tx_0.Hash) || raw(tx_1.Hash) || ...).
// For an empty slice it returns H("").
func ComputeTxRoot(txs []Transaction) (string, error) {
	if len(txs) == 0 {
		return HashBytes(nil), nil
	}
	buf := make([]byte, 0, len(txs)*sha256.Size)
	for i, tx := range txs {
		raw, err := DecodeHash(tx.Hash)
		if err != nil {
			return "", fmt.Errorf("tx[%d] hash: %w", i, err)
		}
		buf = append(buf, raw...)
	}
	return HashBytes(buf), nil
}

// ComputeReceiptRoot computes ReceiptRoot = H(json.Marshal(receipts)).
func ComputeReceiptRoot(receipts []Receipt) (string, error) {
	normalized := make([]Receipt, len(receipts))
	for i, r := range receipts {
		if r.Codes == nil {
			r.Codes = []string{}
		}
		normalized[i] = r
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("marshal receipts: %w", err)
	}
	return HashBytes(raw), nil
}

// HashBlockHeader computes block.Hash per Section 8.3.
func HashBlockHeader(block Block) string {
	var b bytes.Buffer
	b.WriteString(block.ChainID)
	b.WriteByte('|')
	b.WriteString(strconv.FormatUint(block.Height, 10))
	b.WriteByte('|')
	b.WriteString(block.PrevHash)
	b.WriteByte('|')
	b.WriteString(strconv.FormatInt(block.TimestampMs, 10))
	b.WriteByte('|')
	b.WriteString(block.TxRoot)
	b.WriteByte('|')
	b.WriteString(block.ReceiptRoot)
	b.WriteByte('|')
	b.WriteString(block.Proposer)
	return HashBytes(b.Bytes())
}
