package blockchain

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// DeterministicKeyPair derives an Ed25519 key pair from SHA256(chainID + "/" + id).
// Intended for development fixtures only.
func DeterministicKeyPair(chainID, id string) (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := sha256.Sum256([]byte(chainID + "/" + id))
	priv := ed25519.NewKeyFromSeed(seed[:])
	pub, _ := priv.Public().(ed25519.PublicKey)
	return pub, priv
}

// GenerateKeyPair creates a cryptographically random Ed25519 key pair.
func GenerateKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate ed25519 key: %w", err)
	}
	return pub, priv, nil
}

// EncodePrivateKeySeed encodes the 32-byte Ed25519 seed as standard base64.
func EncodePrivateKeySeed(priv ed25519.PrivateKey) string {
	return base64.StdEncoding.EncodeToString(priv.Seed())
}

// DecodePrivateKeySeed decodes a base64 standard-encoded 32-byte Ed25519 seed.
func DecodePrivateKeySeed(encoded string) (ed25519.PrivateKey, error) {
	seed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode private key base64: %w", err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("invalid ed25519 seed length %d: want %d", len(seed), ed25519.SeedSize)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// EncodePublicKey encodes a 32-byte Ed25519 public key as standard base64.
func EncodePublicKey(pub ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(pub)
}

// DecodePublicKey decodes a base64 standard-encoded 32-byte Ed25519 public key.
func DecodePublicKey(encoded string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode public key base64: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid ed25519 public key length %d: want %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

// SignHash signs the 32-byte raw hash with priv and returns standard base64 signature.
func SignHash(priv ed25519.PrivateKey, hashHex string) (string, error) {
	raw, err := DecodeHash(hashHex)
	if err != nil {
		return "", fmt.Errorf("decode hash for signing: %w", err)
	}
	sig := ed25519.Sign(priv, raw)
	return base64.StdEncoding.EncodeToString(sig), nil
}

// VerifyHashSignature verifies a standard base64 Ed25519 signature over the raw 32-byte hash.
func VerifyHashSignature(pub ed25519.PublicKey, hashHex, sigB64 string) bool {
	if len(pub) != ed25519.PublicKeySize {
		return false
	}
	raw, err := DecodeHash(hashHex)
	if err != nil {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pub, raw, sig)
}

// SignTransaction validates canonical payload, computes tx.Hash, and sets tx.Signature.
func SignTransaction(tx *Transaction, priv ed25519.PrivateKey) error {
	if !IsCanonicalPayload(tx.Payload) {
		return NewCodedError(ErrCodeNonCanonicalPayload, "transaction payload is not canonical JSON")
	}
	tx.Hash = HashTransaction(*tx)
	sig, err := SignHash(priv, tx.Hash)
	if err != nil {
		return fmt.Errorf("sign transaction hash: %w", err)
	}
	tx.Signature = sig
	return nil
}

// SignVote creates a validator Vote signature over blockHash.
func SignVote(validatorID, blockHash string, priv ed25519.PrivateKey) (Vote, error) {
	sig, err := SignHash(priv, blockHash)
	if err != nil {
		return Vote{}, fmt.Errorf("sign vote: %w", err)
	}
	return Vote{
		ValidatorID: validatorID,
		BlockHash:   blockHash,
		Signature:   sig,
	}, nil
}
