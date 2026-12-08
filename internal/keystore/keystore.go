// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package keystore keeps private keys on disk, encrypted with a passphrase.
//
// The passphrase is stretched with PBKDF2-HMAC-SHA-256 (600,000 rounds, the
// current OWASP minimum for this function) into an AES-256-GCM key. The salt
// and nonce are random per file. Argon2id would be stronger against GPU
// cracking and is a planned upgrade; PBKDF2 is used now because it ships in
// the Go standard library, which keeps the project dependency-light.
package keystore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nasalifya/naegisq/internal/identity"
)

// Iterations is the PBKDF2 work factor for new files. MinIterations is the
// lowest value Load will accept, so a tampered file cannot weaken the check.
// Both are variables only so that tests can run fast.
var (
	Iterations    = 600_000
	MinIterations = 100_000
)

// MinPassphrase is the shortest passphrase accepted.
const MinPassphrase = 10

// ErrWrongPassphrase is returned when decryption fails. A damaged file gives
// the same error on purpose: the two cases are indistinguishable.
var ErrWrongPassphrase = errors.New("wrong passphrase, or the key file is damaged")

type file struct {
	Version    int    `json:"v"`
	ID         string `json:"id"`
	KDF        string `json:"kdf"`
	Iterations int    `json:"iterations"`
	Salt       []byte `json:"salt"`
	Nonce      []byte `json:"nonce"`
	Ciphertext []byte `json:"ct"`
}

// Save encrypts id's private keys and writes them to path (mode 0600).
func Save(path string, id *identity.Identity, pass []byte) error {
	if len(pass) < MinPassphrase {
		return fmt.Errorf("passphrase must be at least %d characters", MinPassphrase)
	}
	f := file{Version: 1, ID: id.ID, KDF: "pbkdf2-hmac-sha256", Iterations: Iterations}
	f.Salt = make([]byte, 16)
	if _, err := rand.Read(f.Salt); err != nil {
		return err
	}
	aead, err := aeadFor(pass, f.Salt, f.Iterations)
	if err != nil {
		return err
	}
	f.Nonce = make([]byte, aead.NonceSize())
	if _, err := rand.Read(f.Nonce); err != nil {
		return err
	}
	f.Ciphertext = aead.Seal(nil, f.Nonce, id.MarshalSecret(), aad(f))
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

// Load decrypts the key file at path.
func Load(path string, pass []byte) (*identity.Identity, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, errors.New("key file is not valid")
	}
	if f.Version != 1 || f.KDF != "pbkdf2-hmac-sha256" || f.Iterations < MinIterations || len(f.Salt) < 16 {
		return nil, errors.New("key file uses unsupported or weak settings")
	}
	aead, err := aeadFor(pass, f.Salt, f.Iterations)
	if err != nil || len(f.Nonce) != aead.NonceSize() {
		return nil, ErrWrongPassphrase
	}
	secret, err := aead.Open(nil, f.Nonce, f.Ciphertext, aad(f))
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	return identity.FromSecret(f.ID, secret)
}

func aeadFor(pass, salt []byte, iter int) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, string(pass), salt, iter, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// aad binds the identity name and settings to the ciphertext, so renaming a
// key file or lowering its iteration count makes decryption fail.
func aad(f file) []byte {
	b := []byte("NAegisQ/keystore/v1\x00" + f.ID + "\x00" + f.KDF + "\x00")
	return binary.BigEndian.AppendUint32(b, uint32(f.Iterations))
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".key-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
