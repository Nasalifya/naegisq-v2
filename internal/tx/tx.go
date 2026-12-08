// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package tx defines a signed banking transaction and how it is verified.
//
// A transaction is accepted only if ALL of these hold:
//  1. it names the same sender as the public key it is checked against,
//  2. its cryptographic suite is still allowed,
//  3. its timestamp is recent (stops old recordings being replayed),
//  4. its ML-DSA-65 signature is valid,
//  5. its nonce has not been seen before (stops exact replays).
package tx

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/suite"
)

// Version of the transaction format.
const Version = 1

// Domain-separation strings. A signature over a transaction can never be
// mistaken for a signature over anything else the system signs later.
var (
	domainPrefix = []byte("NAegisQ-TX-v1\x00")
	sigContext   = []byte("naegisq/tx/v1")
)

// Errors returned by Verify. Callers can test for them with errors.Is.
var (
	ErrSenderMismatch = errors.New("transaction sender does not match the key")
	ErrStale          = errors.New("transaction timestamp outside the accepted window")
	ErrBadSignature   = errors.New("invalid signature")
	ErrReplay         = errors.New("transaction already seen (replay)")
)

// Transaction is the signed content. Field order is fixed, so the JSON is
// deterministic. The payload is a string rather than a nested object for the
// same reason: it removes any doubt about key ordering.
type Transaction struct {
	Version   int    `json:"v"`
	Suite     string `json:"suite"`
	ID        string `json:"id"`
	Sender    string `json:"sender"`
	Recipient string `json:"recipient"`
	Timestamp int64  `json:"ts"` // Unix seconds, UTC
	Nonce     string `json:"nonce"`
	Payload   string `json:"payload"`
}

// Signed is a transaction plus its signature.
type Signed struct {
	Tx        Transaction `json:"tx"`
	Signature []byte      `json:"sig"`
}

// New builds a transaction with a fresh ID and nonce.
func New(sender, recipient, payload string, now time.Time) (Transaction, error) {
	id, err := randomHex(16)
	if err != nil {
		return Transaction{}, err
	}
	nonce, err := randomHex(16)
	if err != nil {
		return Transaction{}, err
	}
	return Transaction{
		Version:   Version,
		Suite:     suite.Default().ID,
		ID:        id,
		Sender:    sender,
		Recipient: recipient,
		Timestamp: now.UTC().Unix(),
		Nonce:     nonce,
		Payload:   payload,
	}, nil
}

// CanonicalBytes is exactly what gets signed.
func (t Transaction) CanonicalBytes() ([]byte, error) {
	body, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(domainPrefix)+len(body))
	out = append(out, domainPrefix...)
	return append(out, body...), nil
}

// Sign signs a transaction as the given identity.
func Sign(id *identity.Identity, t Transaction) (*Signed, error) {
	if t.Sender != id.ID {
		return nil, ErrSenderMismatch
	}
	if err := suite.CheckForNewData(t.Suite); err != nil {
		return nil, err
	}
	msg, err := t.CanonicalBytes()
	if err != nil {
		return nil, err
	}
	sig, err := id.Sign(msg, sigContext)
	if err != nil {
		return nil, err
	}
	return &Signed{Tx: t, Signature: sig}, nil
}

// LeafHash is the transaction's fingerprint for the audit log built in stage
// 3. It covers the signature as well, so swapping the signature is detected.
func (s Signed) LeafHash() ([32]byte, error) {
	msg, err := s.Tx.CanonicalBytes()
	if err != nil {
		return [32]byte{}, err
	}
	h := sha256.New()
	h.Write([]byte{0x00}) // leaf prefix, as in RFC 6962
	h.Write(msg)
	h.Write(s.Signature)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out, nil
}

// CheckSignature verifies only the sender and the signature, with no clock or
// replay checks. The store uses it to re-check old records for tampering.
func CheckSignature(pub identity.Public, s *Signed) error {
	if s == nil || s.Tx.Sender != pub.ID {
		return ErrSenderMismatch
	}
	msg, err := s.Tx.CanonicalBytes()
	if err != nil {
		return err
	}
	if !pub.Verify(msg, sigContext, s.Signature) {
		return ErrBadSignature
	}
	return nil
}

// Policy sets how strict timestamp checking is.
type Policy struct {
	MaxAge       time.Duration // how old a transaction may be
	MaxClockSkew time.Duration // how far in the future it may be
}

// DefaultPolicy accepts transactions up to 5 minutes old or 1 minute ahead.
func DefaultPolicy() Policy {
	return Policy{MaxAge: 5 * time.Minute, MaxClockSkew: time.Minute}
}

// Verifier checks transactions and remembers recent nonces.
type Verifier struct {
	policy Policy
	mu     sync.Mutex
	seen   map[string]int64 // sender|nonce -> expiry (Unix seconds)
}

// NewVerifier creates a verifier with the given policy.
func NewVerifier(p Policy) *Verifier {
	return &Verifier{policy: p, seen: make(map[string]int64)}
}

// Verify applies every check. now is passed in so tests can control the clock.
func (v *Verifier) Verify(pub identity.Public, s *Signed, now time.Time) error {
	if s == nil {
		return ErrBadSignature
	}
	t := s.Tx
	if t.Sender != pub.ID {
		return ErrSenderMismatch
	}
	if err := suite.CheckForNewData(t.Suite); err != nil {
		return err
	}
	ts := time.Unix(t.Timestamp, 0)
	if ts.Before(now.Add(-v.policy.MaxAge)) || ts.After(now.Add(v.policy.MaxClockSkew)) {
		return ErrStale
	}
	msg, err := t.CanonicalBytes()
	if err != nil {
		return fmt.Errorf("canonicalise: %w", err)
	}
	if !pub.Verify(msg, sigContext, s.Signature) {
		return ErrBadSignature
	}
	// Record the nonce only AFTER the signature is valid, so an attacker who
	// cannot sign cannot fill the table or burn someone else's nonces.
	return v.remember(t.Sender+"|"+t.Nonce, now)
}

func (v *Verifier) remember(key string, now time.Time) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	nowU := now.Unix()
	for k, exp := range v.seen { // drop expired entries
		if exp < nowU {
			delete(v.seen, k)
		}
	}
	if _, dup := v.seen[key]; dup {
		return ErrReplay
	}
	v.seen[key] = now.Add(v.policy.MaxAge + v.policy.MaxClockSkew).Unix()
	return nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
