// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/ledger"
	"github.com/nasalifya/naegisq/internal/store"
	"github.com/nasalifya/naegisq/internal/tx"
)

// setupBank: bank deposits 1000.00 to nasa; nasa pays lifya 250.50; lifya pays nasa 20.00.
// A checkpoint is signed after the first two, so the last payment is not yet covered.
func setupBank(t *testing.T) (path string, ids []string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "b.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	author, _ := identity.New("author")
	s.InitAuthorship(author, now)
	users := map[string]*identity.Identity{}
	for _, id := range []string{"bank", "nasa", "lifya"} {
		u, _ := identity.New(id)
		users[id] = u
		if err := s.AddUser(u.Public(), now); err != nil {
			t.Fatal(err)
		}
	}
	send := func(from, to string, p ledger.Payment) {
		payload, err := ledger.Encode(p)
		if err != nil {
			t.Fatal(err)
		}
		trx, _ := tx.New(from, to, payload, now)
		sg, _ := tx.Sign(users[from], trx)
		if err := s.Accept(sg, now); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sg.Tx.ID)
	}
	send("bank", "nasa", ledger.Payment{Kind: "deposit", AmountMinor: 100000, Currency: "ZMW", Reference: "Opening deposit"})
	send("nasa", "lifya", ledger.Payment{Kind: "payment", AmountMinor: 25050, Currency: "ZMW", Reference: `Rent <img src=x onerror=alert(1)>`})
	if _, err := s.CreateCheckpoint(author, now); err != nil {
		t.Fatal(err)
	}
	send("lifya", "nasa", ledger.Payment{Kind: "payment", AmountMinor: 2000, Currency: "ZMW", Reference: "Lunch"})
	return path, ids
}

func getJSON(t *testing.T, h http.Handler, url string, v any) int {
	t.Helper()
	w := do(h, "GET", url, "127.0.0.1:8080", nil)
	if v != nil {
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatalf("%s: bad JSON: %v\n%s", url, err, w.Body)
		}
	}
	return w.Code
}

func TestAccountsListBalancesAndHideTheAuthorKey(t *testing.T) {
	path, _ := setupBank(t)
	var out struct {
		Currency string
		Accounts []struct {
			ID           string
			Name         string
			KeyID        string `json:"key_id"`
			BalanceMinor int64  `json:"balance_minor"`
			Treasury     bool
		}
	}
	if c := getJSON(t, Handler(path), "/api/accounts", &out); c != 200 {
		t.Fatal(c)
	}
	var ids []string
	bal := map[string]int64{}
	for _, a := range out.Accounts {
		ids = append(ids, a.ID)
		bal[a.ID] = a.BalanceMinor
		if len(a.KeyID) != 9 {
			t.Errorf("key id %q should look like 'AB12 CD34'", a.KeyID)
		}
	}
	if len(ids) != 3 || ids[2] != "bank" || out.Accounts[2].Name != "NAegisQ Treasury" || !out.Accounts[2].Treasury {
		t.Fatalf("accounts: %v", ids)
	}
	for _, id := range ids {
		if id == "author" {
			t.Fatal("the author signing key was listed as a bank account")
		}
	}
	if bal["nasa"] != 100000-25050+2000 || bal["lifya"] != 25050-2000 {
		t.Fatalf("balances: %v", bal)
	}
}

func TestActivityIsNewestFirstWithRunningBalanceAndCoverage(t *testing.T) {
	path, _ := setupBank(t)
	var out struct {
		BalanceMinor int64 `json:"balance_minor"`
		InMinor      int64 `json:"in_minor"`
		OutMinor     int64 `json:"out_minor"`
		Items        []struct {
			Index             int
			Direction         string
			Counterparty      string
			Kind              string
			AmountMinor       int64 `json:"amount_minor"`
			Reference         string
			Covered           bool
			BalanceAfterMinor int64 `json:"balance_after_minor"`
		}
	}
	if c := getJSON(t, Handler(path), "/api/activity?user=nasa", &out); c != 200 {
		t.Fatal(c)
	}
	if len(out.Items) != 3 || out.Items[0].Index != 2 || out.Items[2].Index != 0 {
		t.Fatalf("order: %+v", out.Items)
	}
	last, mid, first := out.Items[0], out.Items[1], out.Items[2]
	if last.Direction != "in" || last.Counterparty != "lifya" || last.AmountMinor != 2000 || last.Covered {
		t.Fatalf("newest: %+v", last)
	}
	if mid.Direction != "out" || !mid.Covered || mid.BalanceAfterMinor != 100000-25050 {
		t.Fatalf("middle: %+v", mid)
	}
	if first.Kind != "deposit" || first.Counterparty != "bank" || first.BalanceAfterMinor != 100000 || !first.Covered {
		t.Fatalf("first: %+v", first)
	}
	if out.BalanceMinor != 76950 || out.InMinor != 102000 || out.OutMinor != 25050 {
		t.Fatalf("totals: %+v", out)
	}
}

func TestActivityRejectsUnknownOrHostileUsers(t *testing.T) {
	path, _ := setupBank(t)
	for _, u := range []string{"", "ghost", "../etc/passwd", "nasa' OR '1'='1", "NASA"} {
		if c := getJSON(t, Handler(path), "/api/activity?user="+url.QueryEscape(u), nil); c != http.StatusNotFound {
			t.Errorf("user %q: got %d, want 404", u, c)
		}
	}
}

func TestTransactionDetailCarriesTheProof(t *testing.T) {
	path, ids := setupBank(t)
	var covered, pending struct {
		Kind      string
		Reference string
		Proof     struct {
			SignatureValid     bool   `json:"signature_valid"`
			SignatureBytes     int    `json:"signature_bytes"`
			SignatureAlgorithm string `json:"signature_algorithm"`
			KeyExchange        string `json:"key_exchange"`
			LogIndex           int    `json:"log_index"`
			LogSize            int    `json:"log_size"`
			CheckpointSize     int    `json:"checkpoint_size"`
			LeafHash           string `json:"leaf_hash"`
		}
	}
	getJSON(t, Handler(path), "/api/tx?id="+ids[1], &covered)
	getJSON(t, Handler(path), "/api/tx?id="+ids[2], &pending)
	p := covered.Proof
	if !p.SignatureValid || p.SignatureBytes != 3309 || p.SignatureAlgorithm != "ML-DSA-65" || p.CheckpointSize != 2 || p.LogIndex != 1 || p.LogSize != 3 || len(p.LeafHash) != 64 {
		t.Fatalf("covered proof: %+v", p)
	}
	if covered.Reference != `Rent <img src=x onerror=alert(1)>` {
		t.Fatalf("reference should be returned verbatim as data: %q", covered.Reference)
	}
	if pending.Proof.CheckpointSize != 0 || !pending.Proof.SignatureValid {
		t.Fatalf("uncovered entry: %+v", pending.Proof)
	}
	if c := getJSON(t, Handler(path), "/api/tx?id=nope", nil); c != http.StatusNotFound {
		t.Fatalf("unknown id: %d", c)
	}
}

func TestTamperedTransactionShowsAnInvalidSignatureInTheDetail(t *testing.T) {
	path, ids := setupBank(t)
	rawExec(t, path, `UPDATE transactions SET payload='{"kind":"payment","amount_minor":99999999,"currency":"ZMW","reference":"x"}' WHERE id='`+ids[1]+`'`)
	var out struct {
		Proof struct {
			SignatureValid bool `json:"signature_valid"`
		}
	}
	getJSON(t, Handler(path), "/api/tx?id="+ids[1], &out)
	if out.Proof.SignatureValid {
		t.Fatal("a tampered transaction still shows a valid signature")
	}
}

func TestNewEndpointsAreGetOnly(t *testing.T) {
	path, _ := setupBank(t)
	for _, u := range []string{"/api/accounts", "/api/activity?user=nasa", "/api/tx?id=x"} {
		if w := do(Handler(path), "POST", u, "127.0.0.1:1", nil); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: %d", u, w.Code)
		}
	}
}
