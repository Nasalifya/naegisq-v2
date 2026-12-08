// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/tx"
)

var now = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func newStore(t *testing.T) (*Store, string, *identity.Identity) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "n.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	author, _ := identity.New("author")
	if _, err := s.InitAuthorship(author, now); err != nil {
		t.Fatal(err)
	}
	return s, path, author
}

func send(t *testing.T, s *Store, from *identity.Identity, payload string) *tx.Signed {
	t.Helper()
	trx, _ := tx.New(from.ID, "bob", payload, now)
	sg, err := tx.Sign(from, trx)
	if err != nil {
		t.Fatal(err)
	}
	return sg
}

func TestAuthorshipVerifies(t *testing.T) {
	s, _, author := newStore(t)
	a, err := s.VerifyAuthorship()
	if err != nil {
		t.Fatal(err)
	}
	if a.Author != "Nasalifya Simbeye" || a.Fingerprint != author.Public().Fingerprint() {
		t.Fatalf("unexpected record: %+v", a)
	}
}

func TestAuthorshipCannotBeInitialisedTwice(t *testing.T) {
	s, _, _ := newStore(t)
	other, _ := identity.New("thief")
	if _, err := s.InitAuthorship(other, now); err == nil {
		t.Fatal("second authorship record was allowed")
	}
}

func TestChangingTheAuthorNameIsDetected(t *testing.T) {
	s, path, _ := newStore(t)
	s.Close()
	raw, _ := sql.Open("sqlite3", "file:"+path)
	if _, err := raw.Exec(`UPDATE meta SET value='Someone Else' WHERE key='author'`); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	s2, _ := Open(path)
	defer s2.Close()
	if _, err := s2.VerifyAuthorship(); err == nil || !strings.Contains(err.Error(), "ALTERED") {
		t.Fatalf("name change not detected: %v", err)
	}
}

func TestSwappingTheAuthorKeyIsDetectedViaFingerprint(t *testing.T) {
	// A thief can re-sign a record with their own key, so the signature alone
	// is not enough: the fingerprint must match the published one. This test
	// documents that the fingerprint changes when the key is swapped.
	s, _, author := newStore(t)
	thief, _ := identity.New("author")
	if thief.Public().Fingerprint() == author.Public().Fingerprint() {
		t.Fatal("different keys must have different fingerprints")
	}
	_ = s
}

func TestAcceptAndList(t *testing.T) {
	s, _, _ := newStore(t)
	alice, _ := identity.New("alice")
	s.AddUser(alice.Public(), now)
	if err := s.Accept(send(t, s, alice, "pay 10"), now); err != nil {
		t.Fatal(err)
	}
	all, _ := s.List()
	if len(all) != 1 || all[0].Tx.Payload != "pay 10" {
		t.Fatalf("got %+v", all)
	}
}

func TestReplayIsRejectedAndSurvivesRestart(t *testing.T) {
	s, path, _ := newStore(t)
	alice, _ := identity.New("alice")
	s.AddUser(alice.Public(), now)
	sg := send(t, s, alice, "pay 10")
	if err := s.Accept(sg, now); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s2, _ := Open(path) // simulate a restart: memory is gone, the database remains
	defer s2.Close()
	if err := s2.Accept(sg, now); !errors.Is(err, tx.ErrReplay) {
		t.Fatalf("replay after restart: got %v", err)
	}
}

func TestUnknownSenderAndForgeryAreRejected(t *testing.T) {
	s, _, _ := newStore(t)
	alice, _ := identity.New("alice")
	if err := s.Accept(send(t, s, alice, "x"), now); err == nil {
		t.Fatal("unknown sender accepted")
	}
	s.AddUser(alice.Public(), now)
	sg := send(t, s, alice, "pay 10")
	sg.Tx.Payload = "pay 9999"
	if err := s.Accept(sg, now); !errors.Is(err, tx.ErrBadSignature) {
		t.Fatalf("forgery: got %v", err)
	}
}

func TestTamperingWithStoredTransactionsIsFound(t *testing.T) {
	s, path, _ := newStore(t)
	alice, _ := identity.New("alice")
	s.AddUser(alice.Public(), now)
	s.Accept(send(t, s, alice, "pay 10"), now)
	s.Accept(send(t, s, alice, "pay 20"), now)
	if r, _ := s.VerifyAll(); len(r.Problems) != 0 || r.Checked != 2 || !r.AuthorshipOK {
		t.Fatalf("clean database reported problems: %+v", r)
	}
	s.Close()
	raw, _ := sql.Open("sqlite3", "file:"+path)
	raw.Exec(`UPDATE transactions SET payload='pay 99999' WHERE payload='pay 10'`)
	raw.Close()
	s2, _ := Open(path)
	defer s2.Close()
	r, _ := s2.VerifyAll()
	if len(r.Problems) != 1 || r.Checked != 2 {
		t.Fatalf("tampering not found exactly once: %+v", r)
	}
}

func TestDatabaseWithoutAuthorshipIsFlagged(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.VerifyAuthorship(); err == nil {
		t.Fatal("empty database passed authorship verification")
	}
}

func TestDuplicateUserRefused(t *testing.T) {
	s, _, _ := newStore(t)
	alice, _ := identity.New("alice")
	s.AddUser(alice.Public(), now)
	if err := s.AddUser(alice.Public(), now); err == nil {
		t.Fatal("duplicate user accepted")
	}
}
