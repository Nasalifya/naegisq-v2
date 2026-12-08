// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/store"
	"github.com/nasalifya/naegisq/internal/tx"
)

// setup builds a database with an author, a user, three transactions and a checkpoint.
func setup(t *testing.T) (path string, txIDs []string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "n.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	author, _ := identity.New("author")
	if _, err := s.InitAuthorship(author, now); err != nil {
		t.Fatal(err)
	}
	nasa, _ := identity.New("nasa")
	s.AddUser(nasa.Public(), now)
	for _, note := range []string{"pay 1", "<script>alert(1)</script>", "pay 3"} {
		trx, _ := tx.New("nasa", "lifya", note, now)
		sg, _ := tx.Sign(nasa, trx)
		if err := s.Accept(sg, now); err != nil {
			t.Fatal(err)
		}
		txIDs = append(txIDs, sg.Tx.ID)
	}
	if _, err := s.CreateCheckpoint(author, now); err != nil {
		t.Fatal(err)
	}
	return path, txIDs
}

func do(h http.Handler, method, url, host string, body io.Reader) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, body)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestStatusReportsAVerifiedLog(t *testing.T) {
	path, _ := setup(t)
	w := do(Handler(path), "GET", "/api/status", "127.0.0.1:8080", nil)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var s struct {
		OK      bool `json:"ok"`
		LogSize int  `json:"log_size"`
		Author  struct{ Name, Fingerprint string }
	}
	json.Unmarshal(w.Body.Bytes(), &s)
	if !s.OK || s.LogSize != 3 || s.Author.Name != "Nasalifya Simbeye" || len(s.Author.Fingerprint) != 24 {
		t.Fatalf("unexpected status: %s", w.Body)
	}
}

func TestStatusShowsTamperingWhenTheDatabaseIsAltered(t *testing.T) {
	path, ids := setup(t)
	s, _ := store.Open(path)
	s.Close()
	rawExec(t, path, `UPDATE transactions SET payload='pay 999999' WHERE id='`+ids[0]+`'`)
	w := do(Handler(path), "GET", "/api/status", "localhost:8080", nil)
	var out struct {
		OK       bool     `json:"ok"`
		Problems []string `json:"problems"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if out.OK || len(out.Problems) == 0 {
		t.Fatalf("tampering not reported: %s", w.Body)
	}
}

func TestHostHeaderMustBeLoopback(t *testing.T) {
	path, _ := setup(t)
	h := Handler(path)
	for _, host := range []string{"evil.example.com", "evil.example.com:8080", "127.0.0.1.evil.com", "192.168.1.5:8080", ""} {
		if w := do(h, "GET", "/api/status", host, nil); w.Code != http.StatusForbidden {
			t.Errorf("host %q: got %d, want 403 (DNS rebinding defence)", host, w.Code)
		}
	}
	for _, host := range []string{"127.0.0.1:8080", "localhost:9", "[::1]:8080", "localhost"} {
		if w := do(h, "GET", "/api/status", host, nil); w.Code != 200 {
			t.Errorf("host %q rejected: %d", host, w.Code)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	path, _ := setup(t)
	for _, url := range []string{"/", "/api/status", "/app.js"} {
		w := do(Handler(path), "GET", url, "127.0.0.1:8080", nil)
		h := w.Header()
		if !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'none'") ||
			h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" ||
			h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: missing a security header: %v", url, h)
		}
	}
}

func TestStaticPageHasNoInlineScriptOrOutsideResources(t *testing.T) {
	path, _ := setup(t)
	body := do(Handler(path), "GET", "/", "127.0.0.1:1", nil).Body.String()
	if strings.Contains(body, "<script>") || strings.Contains(body, "http://") || strings.Contains(body, "https://") {
		t.Fatal("index.html has inline script or external resources, which the CSP would block anyway")
	}
	js := do(Handler(path), "GET", "/app.js", "127.0.0.1:1", nil).Body.String()
	if strings.Contains(js, "innerHTML") || strings.Contains(js, "eval(") || strings.Contains(js, "document.write") {
		t.Fatal("app.js uses an unsafe DOM API")
	}
}

func TestTransactionsAreReturnedAsDataNotMarkup(t *testing.T) {
	path, _ := setup(t)
	w := do(Handler(path), "GET", "/api/transactions", "127.0.0.1:1", nil)
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type %q", ct)
	}
	if !strings.Contains(w.Body.String(), "alert(1)") { // delivered verbatim, rendered by textContent
		t.Fatal("payload missing from response")
	}
}

func TestOnlyGetOnReadEndpointsAndOnlyPostOnCheck(t *testing.T) {
	path, _ := setup(t)
	h := Handler(path)
	for _, u := range []string{"/api/status", "/api/transactions", "/api/receipt?id=x"} {
		if w := do(h, "POST", u, "127.0.0.1:1", strings.NewReader("{}")); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: got %d", u, w.Code)
		}
	}
	if w := do(h, "GET", "/api/check-receipt", "127.0.0.1:1", nil); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET check-receipt: got %d", w.Code)
	}
}

func TestReceiptRoundTripThroughTheAPI(t *testing.T) {
	path, ids := setup(t)
	h := Handler(path)
	w := do(h, "GET", "/api/receipt?id="+ids[1], "127.0.0.1:1", nil)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "receipt-") {
		t.Fatalf("receipt: %d %v", w.Code, w.Header())
	}
	receipt := w.Body.Bytes()
	c := do(h, "POST", "/api/check-receipt", "127.0.0.1:1", bytes.NewReader(receipt))
	var res struct {
		Valid       bool   `json:"valid"`
		Fingerprint string `json:"fingerprint"`
	}
	json.Unmarshal(c.Body.Bytes(), &res)
	if !res.Valid || len(res.Fingerprint) != 24 {
		t.Fatalf("valid receipt rejected: %s", c.Body)
	}
	// alter it
	var rc store.Receipt
	if err := json.Unmarshal(receipt, &rc); err != nil {
		t.Fatal(err)
	}
	rc.Tx.Tx.Payload = "pay 999999" // change what the receipt claims was sent
	altered, _ := json.Marshal(rc)
	c = do(h, "POST", "/api/check-receipt", "127.0.0.1:1", bytes.NewReader(altered))
	res.Valid = true
	json.Unmarshal(c.Body.Bytes(), &res)
	if res.Valid {
		t.Fatalf("altered receipt accepted: %s", c.Body)
	}
}

func TestReceiptForUnknownIDAndGarbageBodies(t *testing.T) {
	path, _ := setup(t)
	h := Handler(path)
	if w := do(h, "GET", "/api/receipt?id=nope", "127.0.0.1:1", nil); w.Code != http.StatusNotFound {
		t.Errorf("unknown id: %d", w.Code)
	}
	if w := do(h, "POST", "/api/check-receipt", "127.0.0.1:1", strings.NewReader("not json")); w.Code != http.StatusBadRequest {
		t.Errorf("garbage: %d", w.Code)
	}
	big := strings.NewReader(`{"x":"` + strings.Repeat("a", 2<<20) + `"}`)
	if w := do(h, "POST", "/api/check-receipt", "127.0.0.1:1", big); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: %d", w.Code)
	}
}

func TestIsLoopbackAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:8080": true, "localhost:80": true, "[::1]:9": true,
		"0.0.0.0:8080": false, ":8080": false, "192.168.1.2:80": false, "example.com:80": false, "nonsense": false,
	} {
		if IsLoopbackAddr(addr) != want {
			t.Errorf("IsLoopbackAddr(%q) = %v, want %v", addr, !want, want)
		}
	}
}
