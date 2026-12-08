// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package store

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/ledger"
	"github.com/nasalifya/naegisq/internal/merkle"
	"github.com/nasalifya/naegisq/internal/tx"
)

var checkpointContext = []byte("naegisq/checkpoint/v1")

// ---- accepting transactions into the log ----

// Accept verifies a signed transaction, stores it and appends it to the
// Merkle log, all in one database transaction. The nonce is made unique by
// the database itself, so replay protection survives restarts.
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
	leaf, err := sg.LeafHash()
	if err != nil {
		return err
	}
	pay, structured, err := ledger.Parse(sg.Tx.Payload)
	if err != nil {
		return err // looks like a payment but is malformed: never treated as a note
	}
	if structured {
		if _, err := s.User(sg.Tx.Recipient); err != nil {
			return fmt.Errorf("recipient: %w", err)
		}
	}
	dbtx, err := s.db.Begin() // immediate: other writers wait, so balances cannot change under us
	if err != nil {
		return err
	}
	defer dbtx.Rollback()
	if structured {
		existing, err := queryTxsFrom(dbtx, listQuery)
		if err != nil {
			return err
		}
		balances, problems := ledger.Replay(existing)
		if len(problems) > 0 {
			return fmt.Errorf("the ledger is already inconsistent (%v); run naegisq verify", problems[0])
		}
		if err := balances.Apply(sg.Tx.Sender, sg.Tx.Recipient, pay); err != nil {
			return err
		}
	}
	_, err = dbtx.Exec(`INSERT INTO transactions(id,sender,recipient,ts,nonce,suite,payload,signature,accepted_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		sg.Tx.ID, sg.Tx.Sender, sg.Tx.Recipient, sg.Tx.Timestamp, sg.Tx.Nonce, sg.Tx.Suite, sg.Tx.Payload, sg.Signature, now.Unix())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "constraint") {
			return tx.ErrReplay
		}
		return err
	}
	var n int
	if err := dbtx.QueryRow(`SELECT COUNT(*) FROM log_leaves`).Scan(&n); err != nil {
		return err
	}
	if _, err := dbtx.Exec(`INSERT INTO log_leaves(idx,tx_id,leaf_hash) VALUES(?,?,?)`, n, sg.Tx.ID, leaf[:]); err != nil {
		return err
	}
	return dbtx.Commit()
}

// backfillLog adds log entries for transactions stored by stage 2, before the
// log existed. It only runs when the log is empty.
func (s *Store) backfillLog() error {
	var logged, stored int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM log_leaves`).Scan(&logged); err != nil {
		return err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&stored); err != nil {
		return err
	}
	if logged != 0 || stored == 0 {
		return nil
	}
	all, err := s.queryTxs(`SELECT id,sender,recipient,ts,nonce,suite,payload,signature FROM transactions ORDER BY accepted_at, id`)
	if err != nil {
		return err
	}
	dbtx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer dbtx.Rollback()
	for i, sg := range all {
		leaf, err := sg.LeafHash()
		if err != nil {
			return err
		}
		if _, err := dbtx.Exec(`INSERT INTO log_leaves(idx,tx_id,leaf_hash) VALUES(?,?,?)`, i, sg.Tx.ID, leaf[:]); err != nil {
			return err
		}
	}
	return dbtx.Commit()
}

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

const listQuery = `SELECT t.id,t.sender,t.recipient,t.ts,t.nonce,t.suite,t.payload,t.signature
		FROM log_leaves l JOIN transactions t ON t.id = l.tx_id ORDER BY l.idx`

func (s *Store) queryTxs(query string, args ...any) ([]tx.Signed, error) {
	return queryTxsFrom(s.db, query, args...)
}

func queryTxsFrom(q querier, query string, args ...any) ([]tx.Signed, error) {
	rows, err := q.Query(query, args...)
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

// List returns stored transactions in log order.
func (s *Store) List() ([]tx.Signed, error) {
	return s.queryTxs(listQuery)
}

// Balances replays the log and returns every account's balance in ngwee,
// plus any ledger problems found while doing so.
func (s *Store) Balances() (ledger.Balances, []error, error) {
	all, err := s.List()
	if err != nil {
		return nil, nil, err
	}
	b, problems := ledger.Replay(all)
	return b, problems, nil
}

type leafRow struct {
	idx  int
	txID string
	hash merkle.Hash
}

func (s *Store) logRows() ([]leafRow, error) {
	rows, err := s.db.Query(`SELECT idx, tx_id, leaf_hash FROM log_leaves ORDER BY idx`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []leafRow
	for rows.Next() {
		var r leafRow
		var h []byte
		if err := rows.Scan(&r.idx, &r.txID, &h); err != nil {
			return nil, err
		}
		if len(h) != 32 {
			return nil, fmt.Errorf("log entry %d has a malformed hash", r.idx)
		}
		copy(r.hash[:], h)
		out = append(out, r)
	}
	return out, rows.Err()
}

// LogSize is the number of entries in the log.
func (s *Store) LogSize() (int, error) {
	var n int
	return n, s.db.QueryRow(`SELECT COUNT(*) FROM log_leaves`).Scan(&n)
}

// ---- checkpoints ----

// Checkpoint is a signed statement: "at this size, the log's root was this".
type Checkpoint struct {
	Size      int
	Root      merkle.Hash
	CreatedAt int64
	Signature []byte
}

// CheckpointMessage is exactly what the author signs. The size is signed next
// to the root because a root alone does not commit to the size.
func CheckpointMessage(databaseID string, size int, root merkle.Hash, created int64) []byte {
	return []byte(strings.Join([]string{
		"NAegisQ log checkpoint v1",
		"database_id=" + databaseID,
		fmt.Sprintf("size=%d", size),
		"root=" + hex.EncodeToString(root[:]),
		fmt.Sprintf("created=%d", created),
	}, "\n"))
}

func (s *Store) meta(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("database has no %q record: was it created by naegisq init?", key)
	}
	return v, err
}

func (s *Store) authorPublic() (identity.Public, error) {
	var pub identity.Public
	j, err := s.meta("author_public")
	if err != nil {
		return pub, err
	}
	return pub, json.Unmarshal([]byte(j), &pub)
}

// CreateCheckpoint signs the current state of the log with the author's key.
// Calling it again without new transactions returns the existing checkpoint.
func (s *Store) CreateCheckpoint(author *identity.Identity, now time.Time) (Checkpoint, error) {
	pub, err := s.authorPublic()
	if err != nil {
		return Checkpoint{}, err
	}
	if author.Public().Fingerprint() != pub.Fingerprint() {
		return Checkpoint{}, errors.New("this key is not the author key of this database")
	}
	dbID, err := s.meta("database_id")
	if err != nil {
		return Checkpoint{}, err
	}
	rows, err := s.logRows()
	if err != nil {
		return Checkpoint{}, err
	}
	if len(rows) == 0 {
		return Checkpoint{}, errors.New("the log is empty: nothing to checkpoint yet")
	}
	root := merkle.Root(hashes(rows))
	if existing, ok, err := s.checkpointAt(len(rows)); err != nil {
		return Checkpoint{}, err
	} else if ok {
		if existing.Root != root {
			return Checkpoint{}, errors.New("a checkpoint for this size exists with a DIFFERENT root: the log has been altered")
		}
		return existing, nil
	}
	cp := Checkpoint{Size: len(rows), Root: root, CreatedAt: now.Unix()}
	cp.Signature, err = author.Sign(CheckpointMessage(dbID, cp.Size, cp.Root, cp.CreatedAt), checkpointContext)
	if err != nil {
		return Checkpoint{}, err
	}
	_, err = s.db.Exec(`INSERT INTO checkpoints(size,root,created_at,signature) VALUES(?,?,?,?)`,
		cp.Size, hex.EncodeToString(cp.Root[:]), cp.CreatedAt, hex.EncodeToString(cp.Signature))
	return cp, err
}

func hashes(rows []leafRow) []merkle.Hash {
	out := make([]merkle.Hash, len(rows))
	for i, r := range rows {
		out[i] = r.hash
	}
	return out
}

func (s *Store) checkpointAt(size int) (Checkpoint, bool, error) {
	cps, err := s.Checkpoints()
	if err != nil {
		return Checkpoint{}, false, err
	}
	for _, c := range cps {
		if c.Size == size {
			return c, true, nil
		}
	}
	return Checkpoint{}, false, nil
}

// Checkpoints lists all checkpoints, smallest first.
func (s *Store) Checkpoints() ([]Checkpoint, error) {
	rows, err := s.db.Query(`SELECT size, root, created_at, signature FROM checkpoints ORDER BY size`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Checkpoint
	for rows.Next() {
		var c Checkpoint
		var rootHex, sigHex string
		if err := rows.Scan(&c.Size, &rootHex, &c.CreatedAt, &sigHex); err != nil {
			return nil, err
		}
		root, err := hex.DecodeString(rootHex)
		if err != nil || len(root) != 32 {
			return nil, fmt.Errorf("checkpoint %d has a malformed root", c.Size)
		}
		copy(c.Root[:], root)
		if c.Signature, err = hex.DecodeString(sigHex); err != nil {
			return nil, fmt.Errorf("checkpoint %d has a malformed signature", c.Size)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---- verification ----

// Report is the result of VerifyAll.
type Report struct {
	Authorship   Authorship
	AuthorshipOK bool
	Checked      int // transactions whose signature and log entry were checked
	LogSize      int
	Checkpoints  int // checkpoints whose signature and root were checked
	Problems     []string
}

// VerifyAll checks everything that can be checked offline: the authorship
// record, every transaction's signature, that each transaction still matches
// its log entry, that no transaction was added or removed behind the log's
// back, and every checkpoint's signature and root.
func (s *Store) VerifyAll() (Report, error) {
	var r Report
	a, err := s.VerifyAuthorship()
	r.Authorship, r.AuthorshipOK = a, err == nil
	if err != nil {
		r.Problems = append(r.Problems, err.Error())
	}

	rows, err := s.logRows()
	if err != nil {
		return r, err
	}
	r.LogSize = len(rows)
	for i, lr := range rows {
		if lr.idx != i {
			r.Problems = append(r.Problems, fmt.Sprintf("log is not contiguous: expected entry %d, found %d", i, lr.idx))
			break
		}
	}

	stored, err := s.queryTxs(`SELECT id,sender,recipient,ts,nonce,suite,payload,signature FROM transactions`)
	if err != nil {
		return r, err
	}
	byID := make(map[string]tx.Signed, len(stored))
	for _, sg := range stored {
		byID[sg.Tx.ID] = sg
	}
	if len(stored) != len(rows) {
		r.Problems = append(r.Problems, fmt.Sprintf("%d transactions are stored but the log has %d entries: records were added or removed outside the log", len(stored), len(rows)))
	}
	for _, lr := range rows {
		sg, ok := byID[lr.txID]
		if !ok {
			r.Problems = append(r.Problems, fmt.Sprintf("log entry %d refers to transaction %s, which is missing", lr.idx, lr.txID))
			continue
		}
		var issues []string
		pub, err := s.User(sg.Tx.Sender)
		if err != nil {
			issues = append(issues, err.Error())
		} else if err := tx.CheckSignature(pub, &sg); err != nil {
			issues = append(issues, err.Error())
		}
		if leaf, err := sg.LeafHash(); err != nil || leaf != lr.hash {
			issues = append(issues, "content no longer matches its log entry")
		}
		if len(issues) > 0 {
			r.Problems = append(r.Problems, fmt.Sprintf("transaction %s (log entry %d): %s", sg.Tx.ID, lr.idx, strings.Join(issues, "; ")))
		}
		r.Checked++
	}

	ordered, err := s.List()
	if err != nil {
		return r, err
	}
	if _, problems := ledger.Replay(ordered); len(problems) > 0 {
		for _, p := range problems {
			r.Problems = append(r.Problems, "ledger: "+p.Error())
		}
	}

	cps, err := s.Checkpoints()
	if err != nil {
		return r, err
	}
	pub, pubErr := s.authorPublic()
	dbID, idErr := s.meta("database_id")
	all := hashes(rows)
	for _, c := range cps {
		if pubErr != nil || idErr != nil {
			r.Problems = append(r.Problems, "cannot check checkpoints: author record is missing")
			break
		}
		if !pub.Verify(CheckpointMessage(dbID, c.Size, c.Root, c.CreatedAt), checkpointContext, c.Signature) {
			r.Problems = append(r.Problems, fmt.Sprintf("checkpoint at size %d: the signature is invalid", c.Size))
			continue
		}
		if c.Size > len(all) {
			r.Problems = append(r.Problems, fmt.Sprintf("checkpoint at size %d, but the log now has only %d entries: records were REMOVED", c.Size, len(all)))
			continue
		}
		if merkle.Root(all[:c.Size]) != c.Root {
			r.Problems = append(r.Problems, fmt.Sprintf("checkpoint at size %d: the log no longer matches its signed root: history was CHANGED", c.Size))
			continue
		}
		r.Checkpoints++
	}
	return r, nil
}

// ---- receipts: proof that one transaction is in the log ----

// Receipt is a portable proof. Anyone can check it offline, without the
// database, using only the receipt and the author's published fingerprint.
type Receipt struct {
	Tx             tx.Signed       `json:"tx"`
	SenderPublic   identity.Public `json:"sender_public"`
	Index          int             `json:"index"`
	TreeSize       int             `json:"tree_size"`
	Proof          []string        `json:"proof"`
	Root           string          `json:"root"`
	CheckpointTime int64           `json:"checkpoint_time"`
	CheckpointSig  string          `json:"checkpoint_signature"`
	DatabaseID     string          `json:"database_id"`
	AuthorPublic   identity.Public `json:"author_public"`
}

// MakeReceipt builds a receipt for a transaction against the newest
// checkpoint that covers it.
func (s *Store) MakeReceipt(txID string) (Receipt, error) {
	rows, err := s.logRows()
	if err != nil {
		return Receipt{}, err
	}
	idx := -1
	for _, r := range rows {
		if r.txID == txID {
			idx = r.idx
		}
	}
	if idx < 0 {
		return Receipt{}, fmt.Errorf("transaction %q is not in the log", txID)
	}
	cps, err := s.Checkpoints()
	if err != nil {
		return Receipt{}, err
	}
	var cp *Checkpoint
	for i := range cps {
		if cps[i].Size > idx && cps[i].Size <= len(rows) {
			cp = &cps[i] // keeps the largest covering checkpoint, since sorted by size
		}
	}
	if cp == nil {
		return Receipt{}, errors.New("no checkpoint covers this transaction yet: run `naegisq checkpoint` first")
	}
	h := hashes(rows)[:cp.Size]
	proof, err := merkle.InclusionProof(idx, h)
	if err != nil {
		return Receipt{}, err
	}
	all, err := s.queryTxs(`SELECT id,sender,recipient,ts,nonce,suite,payload,signature FROM transactions WHERE id=?`, txID)
	if err != nil || len(all) != 1 {
		return Receipt{}, errors.New("transaction record not found")
	}
	sender, err := s.User(all[0].Tx.Sender)
	if err != nil {
		return Receipt{}, err
	}
	author, err := s.authorPublic()
	if err != nil {
		return Receipt{}, err
	}
	dbID, err := s.meta("database_id")
	if err != nil {
		return Receipt{}, err
	}
	rc := Receipt{
		Tx: all[0], SenderPublic: sender, Index: idx, TreeSize: cp.Size,
		Root: hex.EncodeToString(cp.Root[:]), CheckpointTime: cp.CreatedAt,
		CheckpointSig: hex.EncodeToString(cp.Signature), DatabaseID: dbID, AuthorPublic: author,
	}
	for _, p := range proof {
		rc.Proof = append(rc.Proof, hex.EncodeToString(p[:]))
	}
	return rc, nil
}

// VerifyReceipt checks a receipt without any database. On success it returns
// the author's key fingerprint, which the caller must compare with the one
// the author published: the receipt proves consistency, the fingerprint
// proves who signed it.
func VerifyReceipt(rc Receipt) (fingerprint string, err error) {
	if err := tx.CheckSignature(rc.SenderPublic, &rc.Tx); err != nil {
		return "", fmt.Errorf("the transaction's own signature is invalid: %w", err)
	}
	leaf, err := rc.Tx.LeafHash()
	if err != nil {
		return "", err
	}
	root, err := decodeHash(rc.Root)
	if err != nil {
		return "", fmt.Errorf("root: %w", err)
	}
	proof := make([]merkle.Hash, len(rc.Proof))
	for i, p := range rc.Proof {
		if proof[i], err = decodeHash(p); err != nil {
			return "", fmt.Errorf("proof step %d: %w", i, err)
		}
	}
	if !merkle.VerifyInclusion(leaf, rc.Index, rc.TreeSize, proof, root) {
		return "", errors.New("the inclusion proof does not match the root: this transaction is NOT in the signed log")
	}
	sig, err := hex.DecodeString(rc.CheckpointSig)
	if err != nil {
		return "", errors.New("checkpoint signature is malformed")
	}
	if !rc.AuthorPublic.Verify(CheckpointMessage(rc.DatabaseID, rc.TreeSize, root, rc.CheckpointTime), checkpointContext, sig) {
		return "", errors.New("the checkpoint signature is invalid: the root or size was not signed by this author key")
	}
	return rc.AuthorPublic.Fingerprint(), nil
}

func decodeHash(s string) (merkle.Hash, error) {
	var h merkle.Hash
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return h, errors.New("not a 32-byte hex hash")
	}
	copy(h[:], b)
	return h, nil
}
