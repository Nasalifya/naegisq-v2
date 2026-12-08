// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/tx"
)

// fill registers alice and stores n signed transactions; returns their IDs.
func fill(t *testing.T, s *Store, n int) (*identity.Identity, []string) {
	t.Helper()
	alice, _ := identity.New("alice")
	if err := s.AddUser(alice.Public(), now); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := 0; i < n; i++ {
		sg := send(t, s, alice, fmt.Sprintf("pay %d", i))
		if err := s.Accept(sg, now); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sg.Tx.ID)
	}
	return alice, ids
}

// raw opens the database file directly, the way an attacker with file access would.
func raw(t *testing.T, path string, stmts ...string) {
	t.Helper()
	db, err := sql.Open("sqlite3", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func problems(t *testing.T, path string) Report {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.VerifyAll()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func has(r Report, sub string) bool {
	for _, p := range r.Problems {
		if strings.Contains(p, sub) {
			return true
		}
	}
	return false
}

func TestAcceptAppendsToTheLog(t *testing.T) {
	s, _, _ := newStore(t)
	fill(t, s, 3)
	if n, _ := s.LogSize(); n != 3 {
		t.Fatalf("log size %d, want 3", n)
	}
}

func TestCheckpointRules(t *testing.T) {
	s, _, author := newStore(t)
	if _, err := s.CreateCheckpoint(author, now); err == nil {
		t.Fatal("checkpoint of an empty log was allowed")
	}
	fill(t, s, 3)
	thief, _ := identity.New("author")
	if _, err := s.CreateCheckpoint(thief, now); err == nil {
		t.Fatal("a checkpoint was signed with a key that is not the author's")
	}
	c1, err := s.CreateCheckpoint(author, now)
	if err != nil || c1.Size != 3 {
		t.Fatalf("checkpoint: %v %+v", err, c1)
	}
	c2, err := s.CreateCheckpoint(author, now.Add(time.Hour))
	if err != nil || c2.CreatedAt != c1.CreatedAt {
		t.Fatalf("repeat checkpoint should return the existing one: %v", err)
	}
}

func TestCleanLogVerifies(t *testing.T) {
	s, path, author := newStore(t)
	fill(t, s, 4)
	s.CreateCheckpoint(author, now)
	s.Close()
	r := problems(t, path)
	if len(r.Problems) != 0 || r.LogSize != 4 || r.Checked != 4 || r.Checkpoints != 1 || !r.AuthorshipOK {
		t.Fatalf("clean log reported: %+v", r)
	}
}

func TestDeletingTheNewestRecordIsCaughtByACheckpoint(t *testing.T) {
	s, path, author := newStore(t)
	_, ids := fill(t, s, 3)
	s.CreateCheckpoint(author, now)
	s.Close()
	raw(t, path,
		`DELETE FROM log_leaves WHERE tx_id='`+ids[2]+`'`,
		`DELETE FROM transactions WHERE id='`+ids[2]+`'`)
	if r := problems(t, path); !has(r, "REMOVED") {
		t.Fatalf("deleted record not detected: %+v", r.Problems)
	}
}

func TestDeletingAMiddleRecordAndRenumberingIsCaught(t *testing.T) {
	s, path, author := newStore(t)
	_, ids := fill(t, s, 4)
	s.CreateCheckpoint(author, now)
	s.Close()
	raw(t, path,
		`DELETE FROM log_leaves WHERE tx_id='`+ids[1]+`'`,
		`DELETE FROM transactions WHERE id='`+ids[1]+`'`,
		`UPDATE log_leaves SET idx = idx - 1 WHERE idx > 1`)
	if r := problems(t, path); len(r.Problems) == 0 {
		t.Fatal("deleting a middle record and renumbering went unnoticed")
	}
}

func TestDeletingWithoutRenumberingLeavesAGap(t *testing.T) {
	s, path, _ := newStore(t)
	_, ids := fill(t, s, 3)
	s.Close()
	raw(t, path,
		`DELETE FROM log_leaves WHERE tx_id='`+ids[0]+`'`,
		`DELETE FROM transactions WHERE id='`+ids[0]+`'`)
	if r := problems(t, path); !has(r, "not contiguous") {
		t.Fatalf("gap not detected: %+v", r.Problems)
	}
}

func TestRewritingARecordAndItsLogEntryIsStillCaught(t *testing.T) {
	// The attacker changes the payload AND recomputes nothing: the user's
	// signature no longer matches. They cannot re-sign without alice's key.
	s, path, author := newStore(t)
	_, ids := fill(t, s, 3)
	s.CreateCheckpoint(author, now)
	s.Close()
	raw(t, path, `UPDATE transactions SET payload='pay 999999' WHERE id='`+ids[1]+`'`)
	r := problems(t, path)
	if !has(r, "invalid signature") || !has(r, "log entry") {
		t.Fatalf("rewrite not detected: %+v", r.Problems)
	}
}

func TestForgingACheckpointRootIsCaught(t *testing.T) {
	s, path, author := newStore(t)
	fill(t, s, 3)
	s.CreateCheckpoint(author, now)
	s.Close()
	raw(t, path, `UPDATE checkpoints SET root='`+strings.Repeat("ab", 32)+`'`)
	if r := problems(t, path); !has(r, "signature is invalid") {
		t.Fatalf("forged checkpoint root not detected: %+v", r.Problems)
	}
}

func TestInsertingARecordBehindTheLogIsCaught(t *testing.T) {
	s, path, _ := newStore(t)
	fill(t, s, 2)
	s.Close()
	raw(t, path, `INSERT INTO transactions(id,sender,recipient,ts,nonce,suite,payload,signature,accepted_at)
		VALUES('evil','alice','mallory',1,'n','NQ-1','pay everything',x'00',1)`)
	if r := problems(t, path); !has(r, "added or removed outside the log") {
		t.Fatalf("unlogged record not detected: %+v", r.Problems)
	}
}

func TestStageTwoDatabaseIsBackfilled(t *testing.T) {
	s, path, _ := newStore(t)
	fill(t, s, 3)
	s.Close()
	raw(t, path, `DELETE FROM log_leaves`) // what a stage-2 database looks like
	r := problems(t, path)                 // Open() backfills
	if len(r.Problems) != 0 || r.LogSize != 3 {
		t.Fatalf("backfill failed: %+v", r)
	}
}

func TestReceiptRoundTrip(t *testing.T) {
	s, _, author := newStore(t)
	_, ids := fill(t, s, 5)
	if _, err := s.MakeReceipt(ids[2]); err == nil {
		t.Fatal("receipt issued before any checkpoint")
	}
	s.CreateCheckpoint(author, now)
	for i, id := range ids {
		rc, err := s.MakeReceipt(id)
		if err != nil {
			t.Fatal(err)
		}
		// Send it through JSON, as a real receipt file would be.
		j, _ := json.Marshal(rc)
		var back Receipt
		if err := json.Unmarshal(j, &back); err != nil {
			t.Fatal(err)
		}
		fp, err := VerifyReceipt(back)
		if err != nil {
			t.Fatalf("receipt %d rejected: %v", i, err)
		}
		if fp != author.Public().Fingerprint() {
			t.Fatal("receipt reports the wrong author fingerprint")
		}
	}
	if _, err := s.MakeReceipt("no-such-id"); err == nil {
		t.Fatal("receipt for an unknown transaction")
	}
}

func TestAlteredReceiptsAreRejected(t *testing.T) {
	s, _, author := newStore(t)
	_, ids := fill(t, s, 5)
	s.CreateCheckpoint(author, now)
	good, _ := s.MakeReceipt(ids[3])
	edits := map[string]func(*Receipt){
		"payload":         func(r *Receipt) { r.Tx.Tx.Payload = "pay 1000000" },
		"index":           func(r *Receipt) { r.Index = 1 },
		"tree size":       func(r *Receipt) { r.TreeSize = 4 },
		"root":            func(r *Receipt) { r.Root = strings.Repeat("00", 32) },
		"proof step":      func(r *Receipt) { r.Proof = append([]string(nil), r.Proof...); r.Proof[0] = strings.Repeat("11", 32) },
		"proof dropped":   func(r *Receipt) { r.Proof = r.Proof[:len(r.Proof)-1] },
		"checkpoint sig":  func(r *Receipt) { r.CheckpointSig = strings.Repeat("ab", 8) },
		"checkpoint time": func(r *Receipt) { r.CheckpointTime++ },
		"database id":     func(r *Receipt) { r.DatabaseID = "other" },
		"junk hash":       func(r *Receipt) { r.Root = "zz" },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			rc := good
			rc.Proof = append([]string(nil), good.Proof...)
			edit(&rc)
			if _, err := VerifyReceipt(rc); err == nil {
				t.Fatal("altered receipt accepted")
			}
		})
	}
}

func TestAThiefsResignedReceiptShowsADifferentFingerprint(t *testing.T) {
	// A thief with a copy of the database can build a valid-looking receipt
	// under THEIR key. It verifies, but the fingerprint is not yours.
	s, _, author := newStore(t)
	_, ids := fill(t, s, 2)
	s.CreateCheckpoint(author, now)
	rc, _ := s.MakeReceipt(ids[0])

	thief, _ := identity.New("author")
	root, _ := decodeHash(rc.Root)
	sig, _ := thief.Sign(CheckpointMessage(rc.DatabaseID, rc.TreeSize, root, rc.CheckpointTime), checkpointContext)
	rc.AuthorPublic = thief.Public()
	rc.CheckpointSig = fmt.Sprintf("%x", sig)
	fp, err := VerifyReceipt(rc)
	if err != nil {
		t.Fatalf("re-signed receipt should be internally consistent: %v", err)
	}
	if fp == author.Public().Fingerprint() {
		t.Fatal("thief's fingerprint equals the real author's")
	}
}

var _ = tx.Version
