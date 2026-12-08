// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package identity

import (
	"crypto/mlkem"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

// These sizes come from the NIST standards (FIPS 203 and FIPS 204). If a
// library upgrade ever changes them, something is wrong.
func TestKeyAndSignatureSizesMatchTheStandards(t *testing.T) {
	id, err := New("alice")
	if err != nil {
		t.Fatal(err)
	}
	p := id.Public()
	if len(p.SigPub) != 1952 || mldsa65.PublicKeySize != 1952 {
		t.Errorf("ML-DSA-65 public key: got %d, want 1952", len(p.SigPub))
	}
	if mldsa65.SignatureSize != 3309 {
		t.Errorf("ML-DSA-65 signature: got %d, want 3309", mldsa65.SignatureSize)
	}
	if len(p.KEMPub) != mlkem.EncapsulationKeySize768 || len(p.KEMPub) != 1184 {
		t.Errorf("ML-KEM-768 encapsulation key: got %d, want 1184", len(p.KEMPub))
	}
	if mlkem.CiphertextSize768 != 1088 {
		t.Errorf("ML-KEM-768 ciphertext: got %d, want 1088", mlkem.CiphertextSize768)
	}
	if len(p.X25519Pub) != 32 {
		t.Errorf("X25519 public key: got %d, want 32", len(p.X25519Pub))
	}
}

func TestSignVerify(t *testing.T) {
	id, _ := New("alice")
	msg, ctx := []byte("hello"), []byte("ctx")
	sig, err := id.Sign(msg, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !id.Public().Verify(msg, ctx, sig) {
		t.Fatal("valid signature rejected")
	}
	if id.Public().Verify([]byte("hellp"), ctx, sig) {
		t.Fatal("signature accepted for a different message")
	}
	if id.Public().Verify(msg, []byte("other"), sig) {
		t.Fatal("signature accepted under a different context")
	}
}

func TestEmptyIDIsRefused(t *testing.T) {
	if _, err := New(""); err == nil {
		t.Fatal("empty ID must be refused")
	}
}

func TestMalformedPublicKeyDoesNotVerifyOrPanic(t *testing.T) {
	p := Public{ID: "x", SigPub: []byte{1, 2, 3}}
	if p.Verify([]byte("m"), []byte("c"), []byte("s")) {
		t.Fatal("malformed key verified")
	}
}

func TestFingerprintDiffersBetweenIdentities(t *testing.T) {
	a, _ := New("alice")
	b, _ := New("alice")
	if a.Public().Fingerprint() == b.Public().Fingerprint() {
		t.Fatal("two different key sets share a fingerprint")
	}
	if a.Public().Fingerprint() != a.Public().Fingerprint() {
		t.Fatal("fingerprint is not stable")
	}
}

func TestSecretRoundTrip(t *testing.T) {
	a, _ := New("alice")
	b, err := FromSecret("alice", a.MarshalSecret())
	if err != nil {
		t.Fatal(err)
	}
	if a.Public().Fingerprint() != b.Public().Fingerprint() {
		t.Fatal("public keys changed after a secret round trip")
	}
	sig, _ := b.Sign([]byte("m"), []byte("c"))
	if !a.Public().Verify([]byte("m"), []byte("c"), sig) {
		t.Fatal("restored key signs differently")
	}
}

func TestFromSecretRejectsGarbage(t *testing.T) {
	a, _ := New("alice")
	good := a.MarshalSecret()
	for name, in := range map[string][]byte{"empty": nil, "short": good[:10], "truncated": good[:len(good)-1], "trailing": append(append([]byte{}, good...), 0)} {
		if _, err := FromSecret("alice", in); err == nil {
			t.Errorf("%s: garbage was accepted", name)
		}
	}
}
