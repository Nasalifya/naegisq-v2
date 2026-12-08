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

// MarshalSecret serialises the PRIVATE keys. Only the keystore package should
// call this, and only to encrypt the result before it touches the disk.
func (i *Identity) MarshalSecret() []byte {
	var out []byte
	for _, f := range [][]byte{i.sigPriv.Bytes(), i.kemPriv.Bytes(), i.xPriv.Bytes()} {
		out = append(out, byte(len(f)>>24), byte(len(f)>>16), byte(len(f)>>8), byte(len(f)))
		out = append(out, f...)
	}
	return out
}

// FromSecret rebuilds an identity from MarshalSecret output.
func FromSecret(id string, b []byte) (*Identity, error) {
	var parts [3][]byte
	for n := range parts {
		if len(b) < 4 {
			return nil, errors.New("secret key data is truncated")
		}
		l := int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
		b = b[4:]
		if l < 0 || l > len(b) {
			return nil, errors.New("secret key data is corrupt")
		}
		parts[n], b = b[:l], b[l:]
	}
	if len(b) != 0 {
		return nil, errors.New("secret key data has trailing bytes")
	}
	sigPriv := new(mldsa65.PrivateKey)
	if err := sigPriv.UnmarshalBinary(parts[0]); err != nil {
		return nil, fmt.Errorf("ML-DSA key: %w", err)
	}
	sigPub, ok := sigPriv.Public().(*mldsa65.PublicKey)
	if !ok {
		return nil, errors.New("ML-DSA public key could not be derived")
	}
	kemPriv, err := mlkem.NewDecapsulationKey768(parts[1])
	if err != nil {
		return nil, fmt.Errorf("ML-KEM key: %w", err)
	}
	xPriv, err := ecdh.X25519().NewPrivateKey(parts[2])
	if err != nil {
		return nil, fmt.Errorf("X25519 key: %w", err)
	}
	return &Identity{ID: id, sigPub: sigPub, sigPriv: sigPriv, kemPriv: kemPriv, xPriv: xPriv}, nil
}
