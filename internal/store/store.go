// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package store is NAegisQ's SQLite database (pure Go, one file, no server).
//
// Besides users and transactions it holds a signed AUTHORSHIP RECORD: the
// author's name, project, origin and creation time, signed with the author's
// ML-DSA-65 key. Changing any of those fields breaks the signature, and
// `naegisq verify` reports it. The author's key fingerprint, published in the
// README, is what ties the database back to the real author.
package store

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver" // registers the "sqlite3" driver
	_ "github.com/ncruces/go-sqlite3/embed"  // the SQLite engine, compiled to WebAssembly

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/provenance"
	"github.com/nasalifya/naegisq/internal/tx"
)

// SchemaVersion of the database layout.
const SchemaVersion = "1"

var authorshipContext = []byte("naegisq/authorship/v1")

// Store wraps the database.
type Store struct{ db *sql.DB }

// Open opens (creating if needed) the database at path.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite3", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite allows one writer; this avoids lock errors
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  public_json TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS transactions (
  id TEXT PRIMARY KEY,
  sender TEXT NOT NULL REFERENCES users(id),
  recipient TEXT NOT NULL,
  ts INTEGER NOT NULL,
  nonce TEXT NOT NULL,
  suite TEXT NOT NULL,
  payload TEXT NOT NULL,
  signature BLOB NOT NULL,
  accepted_at INTEGER NOT NULL,
  UNIQUE (sender, nonce)
);`)
	return err
}

// ---- authorship record ----

// Authorship is the verified content of the authorship record.
type Authorship struct {
	Author      string
	Project     string
	Origin      string
	Repository  string
	CreatedAt   time.Time
	DatabaseID  string
	Fingerprint string
}

func authorshipMessage(a Authorship) []byte {
	return []byte(strings.Join([]string{
		"NAegisQ authorship record v1",
		"author=" + a.Author,
		"project=" + a.Project,
		"origin=" + a.Origin,
		"repository=" + a.Repository,
		"created=" + a.CreatedAt.UTC().Format(time.RFC3339),
		"database_id=" + a.DatabaseID,
	}, "\n"))
}

// InitAuthorship stores and signs the authorship record. It can only be done
// once per database.
func (s *Store) InitAuthorship(author *identity.Identity, now time.Time) (Authorship, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM meta WHERE key='authorship_sig'`).Scan(&n); err != nil {
		return Authorship{}, err
	}
	if n > 0 {
		return Authorship{}, errors.New("this database already has an authorship record")
	}
	raw := make([]byte, 16)
	if _, err := randRead(raw); err != nil {
		return Authorship{}, err
	}
	pub := author.Public()
	a := Authorship{
		Author: provenance.Author, Project: provenance.Project, Origin: provenance.Origin,
		Repository: provenance.Repository, CreatedAt: now.UTC().Truncate(time.Second),
		DatabaseID: hex.EncodeToString(raw), Fingerprint: pub.Fingerprint(),
	}
	sig, err := author.Sign(authorshipMessage(a), authorshipContext)
	if err != nil {
		return Authorship{}, err
	}
	pubJSON, _ := json.Marshal(pub)
	kv := map[string]string{
		"schema_version": SchemaVersion,
		"author":         a.Author, "project": a.Project, "origin": a.Origin, "repository": a.Repository,
		"created":        a.CreatedAt.Format(time.RFC3339),
		"database_id":    a.DatabaseID,
		"author_public":  string(pubJSON),
		"authorship_sig": hex.EncodeToString(sig),
	}
	txn, err := s.db.Begin()
	if err != nil {
		return Authorship{}, err
	}
	defer txn.Rollback()
	for k, v := range kv {
		if _, err := txn.Exec(`INSERT INTO meta(key,value) VALUES(?,?)`, k, v); err != nil {
			return Authorship{}, err
		}
	}
	if _, err := txn.Exec(`INSERT INTO users(id,public_json,fingerprint,created_at) VALUES(?,?,?,?)`,
		pub.ID, string(pubJSON), pub.Fingerprint(), now.Unix()); err != nil {
		return Authorship{}, err
	}
	return a, txn.Commit()
}

// VerifyAuthorship re-checks the signed authorship record.
func (s *Store) VerifyAuthorship() (Authorship, error) {
	m := map[string]string{}
	rows, err := s.db.Query(`SELECT key, value FROM meta`)
	if err != nil {
		return Authorship{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return Authorship{}, err
		}
		m[k] = v
	}
	if m["authorship_sig"] == "" {
		return Authorship{}, errors.New("no authorship record: this database was not created by naegisq init")
	}
	created, err := time.Parse(time.RFC3339, m["created"])
	if err != nil {
		return Authorship{}, errors.New("authorship record: bad creation time")
	}
	var pub identity.Public
	if err := json.Unmarshal([]byte(m["author_public"]), &pub); err != nil {
		return Authorship{}, errors.New("authorship record: bad public key")
	}
	sig, err := hex.DecodeString(m["authorship_sig"])
	if err != nil {
		return Authorship{}, errors.New("authorship record: bad signature encoding")
	}
	a := Authorship{
		Author: m["author"], Project: m["project"], Origin: m["origin"], Repository: m["repository"],
		CreatedAt: created, DatabaseID: m["database_id"], Fingerprint: pub.Fingerprint(),
	}
	if !pub.Verify(authorshipMessage(a), authorshipContext, sig) {
		return a, errors.New("AUTHORSHIP RECORD HAS BEEN ALTERED: the signature does not match")
	}
	return a, nil
}

// ---- users ----

// AddUser registers a public identity.
func (s *Store) AddUser(pub identity.Public, now time.Time) error {
	j, _ := json.Marshal(pub)
	_, err := s.db.Exec(`INSERT INTO users(id,public_json,fingerprint,created_at) VALUES(?,?,?,?)`,
		pub.ID, string(j), pub.Fingerprint(), now.Unix())
	if err != nil {
		return fmt.Errorf("add user %q: %w", pub.ID, err)
	}
	return nil
}

// User looks up a registered public identity.
func (s *Store) User(id string) (identity.Public, error) {
	var j string
	err := s.db.QueryRow(`SELECT public_json FROM users WHERE id=?`, id).Scan(&j)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Public{}, fmt.Errorf("unknown user %q", id)
	}
	if err != nil {
		return identity.Public{}, err
	}
	var p identity.Public
	return p, json.Unmarshal([]byte(j), &p)
}

// UserIDs lists registered user IDs.
func (s *Store) UserIDs() ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ---- transactions ----

// Accept verifies a signed transaction and stores it. The nonce is made
// unique by the database itself, so replay protection survives restarts.
func (s *Store) Accept(sg *tx.Signed, now time.Time) error {
	if sg == nil {
		return tx.ErrBadSignature
	}
	pub, err := s.User(sg.Tx.Sender)
	if err != nil {
		return err
	}
	// A fresh in-memory verifier does the time-window and signature checks;
	// the UNIQUE (sender, nonce) constraint below is the durable replay check.
	if err := tx.NewVerifier(tx.DefaultPolicy()).Verify(pub, sg, now); err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO transactions(id,sender,recipient,ts,nonce,suite,payload,signature,accepted_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		sg.Tx.ID, sg.Tx.Sender, sg.Tx.Recipient, sg.Tx.Timestamp, sg.Tx.Nonce, sg.Tx.Suite, sg.Tx.Payload, sg.Signature, now.Unix())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "constraint") {
			return tx.ErrReplay
		}
		return err
	}
	return nil
}

// List returns stored transactions, oldest first.
func (s *Store) List() ([]tx.Signed, error) {
	rows, err := s.db.Query(`SELECT id,sender,recipient,ts,nonce,suite,payload,signature FROM transactions ORDER BY accepted_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tx.Signed
	for rows.Next() {
		var t tx.Transaction
		var sig []byte
		if err := rows.Scan(&t.ID, &t.Sender, &t.Recipient, &t.Timestamp, &t.Nonce, &t.Suite, &t.Payload, &sig); err != nil {
			return nil, err
		}
		t.Version = tx.Version
		out = append(out, tx.Signed{Tx: t, Signature: sig})
	}
	return out, rows.Err()
}

// Report is the result of VerifyAll.
type Report struct {
	Authorship   Authorship
	AuthorshipOK bool
	Checked      int
	Problems     []string
}

// VerifyAll checks the authorship record and every stored transaction's
// signature. Problems lists every record that fails.
func (s *Store) VerifyAll() (Report, error) {
	var r Report
	a, err := s.VerifyAuthorship()
	r.Authorship = a
	r.AuthorshipOK = err == nil
	if err != nil {
		r.Problems = append(r.Problems, err.Error())
	}
	all, err := s.List()
	if err != nil {
		return r, err
	}
	for _, sg := range all {
		sg := sg
		pub, err := s.User(sg.Tx.Sender)
		if err != nil {
			r.Problems = append(r.Problems, fmt.Sprintf("transaction %s: %v", sg.Tx.ID, err))
			continue
		}
		if err := tx.CheckSignature(pub, &sg); err != nil {
			r.Problems = append(r.Problems, fmt.Sprintf("transaction %s: %v", sg.Tx.ID, err))
		}
		r.Checked++
	}
	return r, nil
}
