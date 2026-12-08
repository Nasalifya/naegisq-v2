// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package tx

import (
	"errors"
	"testing"
	"time"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/suite"
)

var now = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func setup(t *testing.T) (*identity.Identity, *Verifier, *Signed) {
	t.Helper()
	alice, err := identity.New("alice")
	if err != nil {
		t.Fatal(err)
	}
	trx, err := New("alice", "bob", "Transfer 5000 ZMW to account 002", now)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := Sign(alice, trx)
	if err != nil {
		t.Fatal(err)
	}
	return alice, NewVerifier(DefaultPolicy()), signed
}

func TestValidTransactionIsAccepted(t *testing.T) {
	alice, v, s := setup(t)
	if err := v.Verify(alice.Public(), s, now); err != nil {
		t.Fatalf("valid transaction rejected: %v", err)
	}
}

func TestAlteringAnyFieldBreaksTheSignature(t *testing.T) {
	alice, _, base := setup(t)
	edits := map[string]func(*Signed){
		"payload":   func(s *Signed) { s.Tx.Payload = "Transfer 9999 ZMW to account 002" },
		"recipient": func(s *Signed) { s.Tx.Recipient = "mallory" },
		"timestamp": func(s *Signed) { s.Tx.Timestamp++ },
		"nonce":     func(s *Signed) { s.Tx.Nonce = flip(s.Tx.Nonce) },
		"id":        func(s *Signed) { s.Tx.ID = flip(s.Tx.ID) },
		"signature": func(s *Signed) { s.Signature[0] ^= 1 },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			cp := *base
			cp.Signature = append([]byte(nil), base.Signature...)
			edit(&cp)
			err := NewVerifier(DefaultPolicy()).Verify(alice.Public(), &cp, now)
			if !errors.Is(err, ErrBadSignature) {
				t.Fatalf("expected ErrBadSignature, got %v", err)
			}
		})
	}
}

func TestReplayIsRejected(t *testing.T) {
	alice, v, s := setup(t)
	if err := v.Verify(alice.Public(), s, now); err != nil {
		t.Fatal(err)
	}
	if err := v.Verify(alice.Public(), s, now.Add(time.Second)); !errors.Is(err, ErrReplay) {
		t.Fatalf("expected ErrReplay, got %v", err)
	}
}

func TestInvalidSignatureDoesNotBurnTheNonce(t *testing.T) {
	alice, v, s := setup(t)
	forged := *s
	forged.Signature = append([]byte(nil), s.Signature...)
	forged.Signature[5] ^= 1
	if err := v.Verify(alice.Public(), &forged, now); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("forged signature: %v", err)
	}
	// The genuine transaction must still be accepted afterwards.
	if err := v.Verify(alice.Public(), s, now); err != nil {
		t.Fatalf("genuine transaction rejected after a forgery attempt: %v", err)
	}
}

func TestStaleAndFutureTimestampsAreRejected(t *testing.T) {
	alice, _, s := setup(t)
	if err := NewVerifier(DefaultPolicy()).Verify(alice.Public(), s, now.Add(10*time.Minute)); !errors.Is(err, ErrStale) {
		t.Fatalf("old transaction: expected ErrStale, got %v", err)
	}
	if err := NewVerifier(DefaultPolicy()).Verify(alice.Public(), s, now.Add(-10*time.Minute)); !errors.Is(err, ErrStale) {
		t.Fatalf("future transaction: expected ErrStale, got %v", err)
	}
}

func TestSenderMustMatchKey(t *testing.T) {
	alice, v, s := setup(t)
	mallory, _ := identity.New("mallory")
	if err := v.Verify(mallory.Public(), s, now); !errors.Is(err, ErrSenderMismatch) {
		t.Fatalf("expected ErrSenderMismatch, got %v", err)
	}
	// And a different key claiming alice's name must not verify.
	imposter, _ := identity.New("alice")
	if err := NewVerifier(DefaultPolicy()).Verify(imposter.Public(), s, now); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("imposter key: expected ErrBadSignature, got %v", err)
	}
	_ = alice
}

func TestCannotSignAsSomeoneElse(t *testing.T) {
	mallory, _ := identity.New("mallory")
	trx, _ := New("alice", "bob", "x", now)
	if _, err := Sign(mallory, trx); !errors.Is(err, ErrSenderMismatch) {
		t.Fatalf("expected ErrSenderMismatch, got %v", err)
	}
}

func TestRetiredSuiteIsRefused(t *testing.T) {
	alice, v, s := setup(t)
	downgraded := *s
	downgraded.Tx.Suite = suite.NQ0
	if err := v.Verify(alice.Public(), &downgraded, now); err == nil {
		t.Fatal("downgrade to classical suite was accepted")
	}
	trx, _ := New("alice", "bob", "x", now)
	trx.Suite = suite.NQ0
	if _, err := Sign(alice, trx); err == nil {
		t.Fatal("signing under a retired suite was allowed")
	}
}

func TestSignatureFromAnotherPurposeDoesNotVerify(t *testing.T) {
	alice, v, s := setup(t)
	msg, _ := s.Tx.CanonicalBytes()
	// Same message, signed under a different domain context.
	other, err := alice.Sign(msg, []byte("some/other/purpose"))
	if err != nil {
		t.Fatal(err)
	}
	cp := *s
	cp.Signature = other
	if err := v.Verify(alice.Public(), &cp, now); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("cross-context signature accepted: %v", err)
	}
}

func TestLeafHashChangesWithSignatureAndContent(t *testing.T) {
	_, _, s := setup(t)
	h1, _ := s.LeafHash()

	cp := *s
	cp.Tx.Payload += "!"
	h2, _ := cp.LeafHash()

	cp2 := *s
	cp2.Signature = append([]byte(nil), s.Signature...)
	cp2.Signature[0] ^= 1
	h3, _ := cp2.LeafHash()

	if h1 == h2 || h1 == h3 || h2 == h3 {
		t.Fatal("leaf hash did not change when content or signature changed")
	}
	again, _ := s.LeafHash()
	if again != h1 {
		t.Fatal("leaf hash is not deterministic")
	}
}

func TestExpiredNoncesArePruned(t *testing.T) {
	alice, v, s := setup(t)
	if err := v.Verify(alice.Public(), s, now); err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Hour)
	trx2, _ := New("alice", "bob", "second", later)
	s2, _ := Sign(alice, trx2)
	if err := v.Verify(alice.Public(), s2, later); err != nil {
		t.Fatal(err)
	}
	if len(v.seen) != 1 {
		t.Fatalf("expected old nonce to be pruned, table has %d entries", len(v.seen))
	}
}

// flip always changes the first character, unlike overwriting it with a fixed
// value, which would sometimes leave a random string unchanged.
func flip(s string) string {
	if s[0] == 'a' {
		return "b" + s[1:]
	}
	return "a" + s[1:]
}
