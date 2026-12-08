// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package web serves NAegisQ's local dashboard.
//
// Design choices, all about keeping the attack surface small:
//   - READ-ONLY: it never holds a private key or a passphrase. Signing stays
//     in the command line.
//   - LOOPBACK ONLY: the CLI refuses to bind anything but 127.0.0.1 / ::1,
//     and every request's Host header is checked, which blocks DNS-rebinding
//     (a hostile website talking to your local server through your browser).
//   - The page is static files embedded in the binary, with a strict
//     Content-Security-Policy (no inline script, no outside resources), and
//     the script writes data with textContent only, never innerHTML, so a
//     malicious payload text cannot become script.
package web

import (
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/nasalifya/naegisq/internal/store"
)

//go:embed static
var staticFiles embed.FS

const maxBody = 1 << 20 // 1 MiB

// Handler returns the dashboard for the database at dbPath.
func Handler(dbPath string) http.Handler {
	sub, _ := fs.Sub(staticFiles, "static")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(sub))
	mux.HandleFunc("/api/status", withStore(dbPath, status))
	mux.HandleFunc("/api/transactions", withStore(dbPath, transactions))
	mux.HandleFunc("/api/accounts", withStore(dbPath, accounts))
	mux.HandleFunc("/api/activity", withStore(dbPath, activity))
	mux.HandleFunc("/api/tx", withStore(dbPath, txDetail))
	mux.HandleFunc("/api/receipt", withStore(dbPath, receipt))
	mux.HandleFunc("/api/check-receipt", checkReceipt)
	return guard(mux)
}

// guard applies the Host check and the security headers to every response.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	switch host {
	case "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	return false
}

// IsLoopbackAddr reports whether a listen address is loopback-only.
func IsLoopbackAddr(addr string) bool {
	h, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

type storeHandler func(w http.ResponseWriter, r *http.Request, s *store.Store)

// withStore opens the database for one request, so the page always shows the
// file's current state, including changes made outside the program.
func withStore(dbPath string, h storeHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s, err := store.Open(dbPath)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot open the database"})
			return
		}
		defer s.Close()
		h(w, r, s)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func status(w http.ResponseWriter, _ *http.Request, s *store.Store) {
	rep, err := s.VerifyAll()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "verification could not run"})
		return
	}
	cps, _ := s.Checkpoints()
	type cp struct {
		Size int    `json:"size"`
		Root string `json:"root"`
		Time string `json:"time"`
	}
	out := struct {
		Author struct {
			Name        string `json:"name"`
			Project     string `json:"project"`
			Origin      string `json:"origin"`
			Repository  string `json:"repository"`
			Created     string `json:"created"`
			Fingerprint string `json:"fingerprint"`
			DatabaseID  string `json:"database_id"`
		} `json:"author"`
		AuthorshipOK bool     `json:"authorship_ok"`
		OK           bool     `json:"ok"`
		LogSize      int      `json:"log_size"`
		Checked      int      `json:"transactions_checked"`
		Checkpoints  []cp     `json:"checkpoints"`
		Verified     int      `json:"checkpoints_verified"`
		Problems     []string `json:"problems"`
	}{AuthorshipOK: rep.AuthorshipOK, OK: len(rep.Problems) == 0, LogSize: rep.LogSize,
		Checked: rep.Checked, Verified: rep.Checkpoints, Problems: rep.Problems, Checkpoints: []cp{}}
	if out.Problems == nil {
		out.Problems = []string{}
	}
	a := rep.Authorship
	out.Author.Name, out.Author.Project, out.Author.Origin, out.Author.Repository = a.Author, a.Project, a.Origin, a.Repository
	out.Author.Fingerprint, out.Author.DatabaseID = a.Fingerprint, a.DatabaseID
	if !a.CreatedAt.IsZero() {
		out.Author.Created = a.CreatedAt.UTC().Format(time.RFC3339)
	}
	for _, c := range cps {
		out.Checkpoints = append(out.Checkpoints, cp{c.Size, hex.EncodeToString(c.Root[:]), time.Unix(c.CreatedAt, 0).UTC().Format(time.RFC3339)})
	}
	writeJSON(w, http.StatusOK, out)
}

func transactions(w http.ResponseWriter, r *http.Request, s *store.Store) {
	limit := 200
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 1000 {
		limit = v
	}
	all, err := s.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot read transactions"})
		return
	}
	type row struct {
		Index     int    `json:"index"`
		ID        string `json:"id"`
		Time      string `json:"time"`
		Sender    string `json:"sender"`
		Recipient string `json:"recipient"`
		Payload   string `json:"payload"`
	}
	start := 0
	if len(all) > limit {
		start = len(all) - limit
	}
	rows := []row{}
	for i := start; i < len(all); i++ {
		t := all[i].Tx
		rows = append(rows, row{i, t.ID, time.Unix(t.Timestamp, 0).UTC().Format(time.RFC3339), t.Sender, t.Recipient, t.Payload})
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": len(all), "transactions": rows})
}

func receipt(w http.ResponseWriter, r *http.Request, s *store.Store) {
	id := r.URL.Query().Get("id")
	rc, err := s.MakeReceipt(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	name := "receipt.json"
	if len(id) >= 8 && isHex(id[:8]) {
		name = "receipt-" + id[:8] + ".json"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	writeJSON(w, http.StatusOK, rc)
}

func isHex(s string) bool {
	_, err := hex.DecodeString(s)
	return err == nil
}

// checkReceipt verifies an uploaded receipt. It needs no database and no
// secrets: it is the same offline check as `naegisq check-receipt`.
func checkReceipt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	var rc store.Receipt
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&rc); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "receipt too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is not a valid receipt file"})
		return
	}
	fp, err := store.VerifyReceipt(rc)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	t := rc.Tx.Tx
	writeJSON(w, http.StatusOK, map[string]any{
		"valid": true, "fingerprint": fp, "sender": t.Sender, "recipient": t.Recipient,
		"payload": t.Payload, "index": rc.Index, "tree_size": rc.TreeSize,
		"checkpoint_time": time.Unix(rc.CheckpointTime, 0).UTC().Format(time.RFC3339),
	})
}
