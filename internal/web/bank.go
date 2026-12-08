// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package web

import (
	"encoding/hex"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/nasalifya/naegisq/internal/ledger"
	"github.com/nasalifya/naegisq/internal/store"
	"github.com/nasalifya/naegisq/internal/suite"
	"github.com/nasalifya/naegisq/internal/tx"
)

type account struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	KeyID        string `json:"key_id"`
	Fingerprint  string `json:"fingerprint"`
	BalanceMinor int64  `json:"balance_minor"`
	Treasury     bool   `json:"treasury"`
}

func displayName(id string) string {
	if id == ledger.Treasury {
		return "NAegisQ Treasury"
	}
	r := []rune(id)
	if len(r) == 0 {
		return id
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// keyID is a short, readable form of a key fingerprint, shown like an account number.
func keyID(fp string) string {
	if len(fp) < 8 {
		return fp
	}
	return strings.ToUpper(fp[:4] + " " + fp[4:8])
}

func accounts(w http.ResponseWriter, _ *http.Request, s *store.Store) {
	ids, err := s.UserIDs()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot read accounts"})
		return
	}
	bal, _, err := s.Balances()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot compute balances"})
		return
	}
	out := []account{}
	for _, id := range ids {
		if id == "author" { // the signing key of the database, not a bank customer
			continue
		}
		pub, err := s.User(id)
		if err != nil {
			continue
		}
		out = append(out, account{
			ID: id, Name: displayName(id), KeyID: keyID(pub.Fingerprint()), Fingerprint: pub.Fingerprint(),
			BalanceMinor: bal[id], Treasury: id == ledger.Treasury,
		})
	}
	// customers first, treasury last, otherwise alphabetical
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Treasury != out[j].Treasury {
			return !out[i].Treasury
		}
		return out[i].ID < out[j].ID
	})
	writeJSON(w, http.StatusOK, map[string]any{"currency": ledger.Currency, "accounts": out})
}

// item is one line of an account's activity, from that account's point of view.
type item struct {
	ID                string `json:"id"`
	Index             int    `json:"index"`
	Time              int64  `json:"time"`
	Direction         string `json:"direction"` // "in" or "out"
	Counterparty      string `json:"counterparty"`
	CounterpartyName  string `json:"counterparty_name"`
	Kind              string `json:"kind"` // payment, deposit or note
	AmountMinor       int64  `json:"amount_minor"`
	Reference         string `json:"reference"`
	Covered           bool   `json:"covered"`
	BalanceAfterMinor int64  `json:"balance_after_minor"`
	Rejected          string `json:"rejected,omitempty"` // set if the ledger rules reject this entry
}

func activity(w http.ResponseWriter, r *http.Request, s *store.Store) {
	user := r.URL.Query().Get("user")
	if _, err := s.User(user); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown account"})
		return
	}
	all, err := s.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot read transactions"})
		return
	}
	coveredUpTo := 0
	if cps, err := s.Checkpoints(); err == nil && len(cps) > 0 {
		coveredUpTo = cps[len(cps)-1].Size
	}

	bal := ledger.Balances{}
	var inMinor, outMinor int64
	items := []item{}
	for i, sg := range all {
		t := sg.Tx
		p, structured, perr := ledger.Parse(t.Payload)
		var rejected string
		if structured {
			if perr != nil {
				rejected = perr.Error()
			} else if aerr := bal.Apply(t.Sender, t.Recipient, p); aerr != nil {
				rejected = aerr.Error()
			}
		}
		if t.Sender != user && t.Recipient != user {
			continue
		}
		it := item{ID: t.ID, Index: i, Time: t.Timestamp, Covered: i < coveredUpTo, Rejected: rejected}
		if t.Sender == user {
			it.Direction, it.Counterparty = "out", t.Recipient
		} else {
			it.Direction, it.Counterparty = "in", t.Sender
		}
		it.CounterpartyName = displayName(it.Counterparty)
		switch {
		case structured && perr == nil:
			it.Kind, it.AmountMinor, it.Reference = p.Kind, p.AmountMinor, p.Reference
			if rejected == "" {
				if it.Direction == "in" {
					inMinor += p.AmountMinor
				} else {
					outMinor += p.AmountMinor
				}
			}
		case structured:
			it.Kind, it.Reference = "invalid", "Invalid payment"
		default:
			it.Kind, it.Reference = "note", t.Payload
		}
		it.BalanceAfterMinor = bal[user]
		items = append(items, it)
	}
	// newest first, capped
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	const max = 500
	truncated := len(items) > max
	if truncated {
		items = items[:max]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": user, "name": displayName(user), "balance_minor": bal[user],
		"in_minor": inMinor, "out_minor": outMinor, "currency": ledger.Currency,
		"items": items, "truncated": truncated,
	})
}

func txDetail(w http.ResponseWriter, r *http.Request, s *store.Store) {
	id := r.URL.Query().Get("id")
	all, err := s.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot read transactions"})
		return
	}
	idx := -1
	var sg tx.Signed
	for i, c := range all {
		if c.Tx.ID == id {
			idx, sg = i, c
		}
	}
	if idx < 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "transaction not found"})
		return
	}
	t := sg.Tx
	p, structured, perr := ledger.Parse(t.Payload)
	kind, amount, reference := "note", int64(0), t.Payload
	switch {
	case structured && perr == nil:
		kind, amount, reference = p.Kind, p.AmountMinor, p.Reference
	case structured:
		kind, reference = "invalid", "Invalid payment"
	}
	sender, _ := s.User(t.Sender)
	signatureOK := tx.CheckSignature(sender, &sg) == nil
	leaf, _ := sg.LeafHash()

	proof := map[string]any{
		"signature_valid": signatureOK, "signature_bytes": len(sg.Signature),
		"sender_key_id": keyID(sender.Fingerprint()), "sender_fingerprint": sender.Fingerprint(),
		"log_index": idx, "log_size": len(all), "leaf_hash": hex.EncodeToString(leaf[:]),
		"checkpoint_size": 0, "checkpoint_time": "",
	}
	if st, err := suite.Get(t.Suite); err == nil {
		proof["suite"], proof["signature_algorithm"], proof["key_exchange"] = st.ID, st.Signature, st.KEM
	}
	if cps, err := s.Checkpoints(); err == nil {
		for _, c := range cps { // smallest checkpoint that covers this entry
			if c.Size > idx {
				proof["checkpoint_size"] = c.Size
				proof["checkpoint_time"] = time.Unix(c.CreatedAt, 0).UTC().Format(time.RFC3339)
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": t.ID, "time": t.Timestamp, "sender": t.Sender, "sender_name": displayName(t.Sender),
		"recipient": t.Recipient, "recipient_name": displayName(t.Recipient),
		"kind": kind, "amount_minor": amount, "currency": ledger.Currency, "reference": reference,
		"proof": proof,
	})
}
