// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package hybrid

import (
	"bytes"
	"errors"
	"testing"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/suite"
)

func newPair(t *testing.T) (alice, bob *identity.Identity) {
	t.Helper()
	a, err := identity.New("alice")
	if err != nil {
		t.Fatal(err)
	}
	b, err := identity.New("bob")
	if err != nil {
		t.Fatal(err)
	}
	return a, b
}

func TestRoundTrip(t *testing.T) {
	alice, bob := newPair(t)
	msg := []byte("Transfer 5000 ZMW to account 002")

	env, err := Seal(bob.Public(), alice.ID, msg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(bob, alice.ID, env)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatalf("got %q, want %q", got, msg)
	}
}

func TestCiphertextDoesNotContainPlaintext(t *testing.T) {
	alice, bob := newPair(t)
	msg := []byte("a-very-recognisable-plaintext")
	env, _ := Seal(bob.Public(), alice.ID, msg)
	if bytes.Contains(env.Ciphertext, msg) {
		t.Fatal("plaintext visible in ciphertext")
	}
}

func TestSameMessageEncryptsDifferentlyEachTime(t *testing.T) {
	alice, bob := newPair(t)
	e1, _ := Seal(bob.Public(), alice.ID, []byte("same"))
	e2, _ := Seal(bob.Public(), alice.ID, []byte("same"))
	if bytes.Equal(e1.Ciphertext, e2.Ciphertext) || bytes.Equal(e1.KEMCiphertext, e2.KEMCiphertext) {
		t.Fatal("two encryptions of the same message were identical")
	}
}

func TestWrongRecipientCannotOpen(t *testing.T) {
	alice, bob := newPair(t)
	eve, _ := identity.New("eve")
	env, _ := Seal(bob.Public(), alice.ID, []byte("secret"))
	if _, err := Open(eve, alice.ID, env); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("expected ErrDecrypt, got %v", err)
	}
}

func TestTamperingIsDetected(t *testing.T) {
	alice, bob := newPair(t)
	fresh := func() *Envelope {
		env, _ := Seal(bob.Public(), alice.ID, []byte("secret payload"))
		return env
	}
	cases := map[string]func(*Envelope){
		"ciphertext byte":   func(e *Envelope) { e.Ciphertext[0] ^= 1 },
		"nonce byte":        func(e *Envelope) { e.Nonce[0] ^= 1 },
		"kem ciphertext":    func(e *Envelope) { e.KEMCiphertext[10] ^= 1 },
		"ephemeral x25519":  func(e *Envelope) { e.EphX25519[0] ^= 1 },
		"truncated payload": func(e *Envelope) { e.Ciphertext = e.Ciphertext[:len(e.Ciphertext)-1] },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			env := fresh()
			mutate(env)
			if _, err := Open(bob, alice.ID, env); err == nil {
				t.Fatal("tampered envelope was accepted")
			}
		})
	}
}

func TestSenderIsBoundToEnvelope(t *testing.T) {
	alice, bob := newPair(t)
	env, _ := Seal(bob.Public(), alice.ID, []byte("secret"))
	// Claiming a different sender must fail.
	if _, err := Open(bob, "mallory", env); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("expected ErrDecrypt, got %v", err)
	}
}

func TestRetiredSuiteIsRefused(t *testing.T) {
	alice, bob := newPair(t)
	env, _ := Seal(bob.Public(), alice.ID, []byte("secret"))
	env.Suite = suite.NQ0 // downgrade attempt
	if _, err := Open(bob, alice.ID, env); err == nil {
		t.Fatal("classical-only suite was accepted")
	}
	env.Suite = "NQ-999"
	if _, err := Open(bob, alice.ID, env); err == nil {
		t.Fatal("unknown suite was accepted")
	}
}

func TestBadVersionAndNilAreRefused(t *testing.T) {
	_, bob := newPair(t)
	if _, err := Open(bob, "alice", nil); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("nil envelope: %v", err)
	}
	if _, err := Open(bob, "alice", &Envelope{Version: 99}); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("bad version: %v", err)
	}
}

func TestEmptyPlaintext(t *testing.T) {
	alice, bob := newPair(t)
	env, err := Seal(bob.Public(), alice.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(bob, alice.ID, env)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty plaintext round trip failed: %v %q", err, got)
	}
}
