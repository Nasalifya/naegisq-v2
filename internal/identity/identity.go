// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package identity holds a user's key material.
//
// Each identity has three key pairs, because signing and encryption are
// separate jobs and should never share a key:
//
//	ML-DSA-65   signs transactions            (FIPS 204)
//	ML-KEM-768  receives encrypted data       (FIPS 203)
//	X25519      second, classical KEM half of the hybrid
package identity

import (
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

// Identity is a user with private keys. Keep it in memory only for as long as
// needed. Stage 2 adds encrypted storage on disk.
type Identity struct {
	ID      string
	sigPub  *mldsa65.PublicKey
	sigPriv *mldsa65.PrivateKey
	kemPriv *mlkem.DecapsulationKey768
	xPriv   *ecdh.PrivateKey
}

// Public is the shareable half of an identity.
type Public struct {
	ID        string `json:"id"`
	SigPub    []byte `json:"sig_pub"`    // ML-DSA-65 public key
	KEMPub    []byte `json:"kem_pub"`    // ML-KEM-768 encapsulation key
	X25519Pub []byte `json:"x25519_pub"` // X25519 public key
}

// New generates a fresh identity with the given ID.
func New(id string) (*Identity, error) {
	if id == "" {
		return nil, errors.New("identity ID must not be empty")
	}
	sigPub, sigPriv, err := mldsa65.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ML-DSA-65 key: %w", err)
	}
	kemPriv, err := mlkem.GenerateKey768()
	if err != nil {
		return nil, fmt.Errorf("generate ML-KEM-768 key: %w", err)
	}
	xPriv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate X25519 key: %w", err)
	}
	return &Identity{ID: id, sigPub: sigPub, sigPriv: sigPriv, kemPriv: kemPriv, xPriv: xPriv}, nil
}

// Public returns the shareable keys.
func (i *Identity) Public() Public {
	return Public{
		ID:        i.ID,
		SigPub:    i.sigPub.Bytes(),
		KEMPub:    i.kemPriv.EncapsulationKey().Bytes(),
		X25519Pub: i.xPriv.PublicKey().Bytes(),
	}
}

// Sign signs msg with ML-DSA-65. ctx is a domain-separation string so that a
// signature made for one purpose cannot be reused for another.
func (i *Identity) Sign(msg, ctx []byte) ([]byte, error) {
	sig := make([]byte, mldsa65.SignatureSize)
	// randomized=true uses the "hedged" mode, which is safer against fault attacks.
	if err := mldsa65.SignTo(i.sigPriv, msg, ctx, true, sig); err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	return sig, nil
}

// KEMKey exposes the ML-KEM private key to the hybrid package only.
func (i *Identity) KEMKey() *mlkem.DecapsulationKey768 { return i.kemPriv }

// X25519Key exposes the X25519 private key to the hybrid package only.
func (i *Identity) X25519Key() *ecdh.PrivateKey { return i.xPriv }

// Verify checks an ML-DSA-65 signature made with the matching private key.
func (p Public) Verify(msg, ctx, sig []byte) bool {
	pk := new(mldsa65.PublicKey)
	if err := pk.UnmarshalBinary(p.SigPub); err != nil {
		return false
	}
	return mldsa65.Verify(pk, msg, ctx, sig)
}

// Fingerprint is a short, human-comparable summary of the public keys. Use it
// to confirm out-of-band that you are talking to the right person.
func (p Public) Fingerprint() string {
	h := sha256.New()
	h.Write([]byte(p.ID))
	h.Write(p.SigPub)
	h.Write(p.KEMPub)
	h.Write(p.X25519Pub)
	return hex.EncodeToString(h.Sum(nil)[:12])
}
