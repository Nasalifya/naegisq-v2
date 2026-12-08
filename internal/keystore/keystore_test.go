// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package keystore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasalifya/naegisq/internal/identity"
)

func fast(t *testing.T) {
	t.Helper()
	oi, om := Iterations, MinIterations
	Iterations, MinIterations = 2000, 1000
	t.Cleanup(func() { Iterations, MinIterations = oi, om })
}

func TestSaveLoadRoundTrip(t *testing.T) {
	fast(t)
	id, _ := identity.New("alice")
	p := filepath.Join(t.TempDir(), "alice.key")
	if err := Save(p, id, []byte("correct horse battery")); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p, []byte("correct horse battery"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Public().Fingerprint() != id.Public().Fingerprint() {
		t.Fatal("loaded identity differs")
	}
}

func TestWrongPassphraseFails(t *testing.T) {
	fast(t)
	id, _ := identity.New("alice")
	p := filepath.Join(t.TempDir(), "k")
	Save(p, id, []byte("correct horse battery"))
	if _, err := Load(p, []byte("wrong passphrase!")); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("got %v", err)
	}
}

func TestFileHoldsNoPlaintextKeyMaterial(t *testing.T) {
	fast(t)
	id, _ := identity.New("alice")
	p := filepath.Join(t.TempDir(), "k")
	Save(p, id, []byte("correct horse battery"))
	raw, _ := os.ReadFile(p)
	secret := id.MarshalSecret()
	if strings.Contains(string(raw), string(secret[8:40])) {
		t.Fatal("secret bytes visible in key file")
	}
}

func TestShortPassphraseRefused(t *testing.T) {
	fast(t)
	id, _ := identity.New("alice")
	if err := Save(filepath.Join(t.TempDir(), "k"), id, []byte("short")); err == nil {
		t.Fatal("short passphrase accepted")
	}
}

func TestTamperingIsDetected(t *testing.T) {
	fast(t)
	id, _ := identity.New("alice")
	pass := []byte("correct horse battery")
	edits := map[string]func(*file){
		"rename identity": func(f *file) { f.ID = "mallory" },
		"flip ciphertext": func(f *file) { f.Ciphertext[0] ^= 1 },
		"change salt":     func(f *file) { f.Salt[0] ^= 1 },
		"change nonce":    func(f *file) { f.Nonce[0] ^= 1 },
		"lower iteration": func(f *file) { f.Iterations = 1000 },
		"weak iteration":  func(f *file) { f.Iterations = 1 },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "k")
			Save(p, id, pass)
			raw, _ := os.ReadFile(p)
			var f file
			json.Unmarshal(raw, &f)
			edit(&f)
			raw, _ = json.Marshal(f)
			os.WriteFile(p, raw, 0o600)
			if _, err := Load(p, pass); err == nil {
				t.Fatal("tampered key file was accepted")
			}
		})
	}
}

func TestGarbageFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k")
	os.WriteFile(p, []byte("not json"), 0o600)
	if _, err := Load(p, []byte("whatever1234")); err == nil {
		t.Fatal("garbage accepted")
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing"), []byte("x")); err == nil {
		t.Fatal("missing file accepted")
	}
}
