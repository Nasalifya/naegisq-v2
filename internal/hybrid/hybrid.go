// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package hybrid encrypts data to a recipient using a hybrid key exchange.
//
// Two key exchanges run side by side: X25519 (classical) and ML-KEM-768
// (post-quantum). Their two shared secrets are joined and run through
// HKDF-SHA-256 to make the AES-256-GCM key. An attacker has to break BOTH to
// read the data. That is why browsers and CDNs deploy the same pattern today.
package hybrid

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/suite"
)

// Version of the envelope format.
const Version = 1

// Envelope is the encrypted package that travels between users.
type Envelope struct {
	Version       int    `json:"v"`
	Suite         string `json:"suite"`
	EphX25519     []byte `json:"eph_x25519"` // sender's one-time X25519 public key
	KEMCiphertext []byte `json:"kem_ct"`     // ML-KEM-768 ciphertext
	Nonce         []byte `json:"nonce"`
	Ciphertext    []byte `json:"ct"`
}

// ErrDecrypt is returned for every decryption failure. It is deliberately
// vague so that it does not help an attacker tell failures apart.
var ErrDecrypt = errors.New("decryption failed")

// Seal encrypts plaintext so that only the holder of rcpt's private keys can
// read it. senderID is bound into the encryption so an envelope cannot be
// passed off as coming from someone else.
func Seal(rcpt identity.Public, senderID string, plaintext []byte) (*Envelope, error) {
	s := suite.Default()
	if err := suite.CheckForNewData(s.ID); err != nil {
		return nil, err
	}

	// Classical half: X25519 with a fresh one-time key.
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("x25519 keygen: %w", err)
	}
	rx, err := ecdh.X25519().NewPublicKey(rcpt.X25519Pub)
	if err != nil {
		return nil, fmt.Errorf("recipient x25519 key: %w", err)
	}
	ssX, err := eph.ECDH(rx)
	if err != nil {
		return nil, fmt.Errorf("x25519 exchange: %w", err)
	}

	// Post-quantum half: ML-KEM-768.
	ek, err := mlkem.NewEncapsulationKey768(rcpt.KEMPub)
	if err != nil {
		return nil, fmt.Errorf("recipient ml-kem key: %w", err)
	}
	ssK, kemCT := ek.Encapsulate()

	env := &Envelope{
		Version:       Version,
		Suite:         s.ID,
		EphX25519:     eph.PublicKey().Bytes(),
		KEMCiphertext: kemCT,
	}
	key, err := deriveKey(ssK, ssX, env, rcpt)
	if err != nil {
		return nil, err
	}
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	env.Nonce = make([]byte, aead.NonceSize())
	if _, err := rand.Read(env.Nonce); err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}
	env.Ciphertext = aead.Seal(nil, env.Nonce, plaintext, aad(env, senderID, rcpt.ID))
	return env, nil
}

// Open decrypts an envelope addressed to rcpt.
func Open(rcpt *identity.Identity, senderID string, env *Envelope) ([]byte, error) {
	if env == nil || env.Version != Version {
		return nil, ErrDecrypt
	}
	// Refuse retired suites for new data. Old data would need its own,
	// explicit migration path; we never silently fall back to a weaker suite.
	if err := suite.CheckForNewData(env.Suite); err != nil {
		return nil, err
	}

	ephPub, err := ecdh.X25519().NewPublicKey(env.EphX25519)
	if err != nil {
		return nil, ErrDecrypt
	}
	ssX, err := rcpt.X25519Key().ECDH(ephPub)
	if err != nil {
		return nil, ErrDecrypt
	}
	// ML-KEM uses "implicit rejection": a tampered ciphertext still yields a
	// key, but a random-looking wrong one, so AES-GCM below then fails.
	ssK, err := rcpt.KEMKey().Decapsulate(env.KEMCiphertext)
	if err != nil {
		return nil, ErrDecrypt
	}

	key, err := deriveKey(ssK, ssX, env, rcpt.Public())
	if err != nil {
		return nil, ErrDecrypt
	}
	aead, err := newAEAD(key)
	if err != nil || len(env.Nonce) != aead.NonceSize() {
		return nil, ErrDecrypt
	}
	pt, err := aead.Open(nil, env.Nonce, env.Ciphertext, aad(env, senderID, rcpt.ID))
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// deriveKey combines both shared secrets and binds the result to the whole
// exchange (suite, both ciphertext halves, recipient keys).
func deriveKey(ssK, ssX []byte, env *Envelope, rcpt identity.Public) ([]byte, error) {
	secret := make([]byte, 0, len(ssK)+len(ssX))
	secret = append(secret, ssK...)
	secret = append(secret, ssX...)
	info := lengthPrefixed(
		[]byte("NAegisQ/hybrid-kem/v1"),
		[]byte(env.Suite),
		env.KEMCiphertext,
		env.EphX25519,
		rcpt.KEMPub,
		rcpt.X25519Pub,
	)
	return hkdf.Key(sha256.New, secret, nil, string(info), 32)
}

func aad(env *Envelope, senderID, rcptID string) []byte {
	return lengthPrefixed(
		[]byte("NAegisQ/envelope/v1"),
		[]byte(env.Suite),
		[]byte(senderID),
		[]byte(rcptID),
	)
}

// lengthPrefixed joins fields so that no two different lists of fields can
// produce the same bytes ("ab"+"c" is never confused with "a"+"bc").
func lengthPrefixed(fields ...[]byte) []byte {
	var out []byte
	for _, f := range fields {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(f)))
		out = append(out, n[:]...)
		out = append(out, f...)
	}
	return out
}
