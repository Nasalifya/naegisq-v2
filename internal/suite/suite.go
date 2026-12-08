// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package suite is the single place that names the cryptographic algorithms
// NAegisQ is allowed to use.
//
// Every signed transaction and every encrypted envelope carries a suite ID.
// That is what "crypto-agility" means in practice: when an algorithm is
// weakened or replaced, you add a new suite, move traffic to it, and mark the
// old one Deprecated and then Rejected. No other code needs to change.
package suite

import (
	"fmt"
	"sort"
)

// Status says whether a suite may still be used.
type Status string

const (
	// Active suites may be used to create and accept new data.
	Active Status = "active"
	// Deprecated suites are still accepted when reading old data, but must not
	// be used to create new data.
	Deprecated Status = "deprecated"
	// Rejected suites are refused everywhere.
	Rejected Status = "rejected"
)

// Suite names one complete set of algorithms.
type Suite struct {
	ID        string
	KEM       string
	Signature string
	AEAD      string
	KDF       string
	Status    Status
	Note      string
}

// Suite IDs.
const (
	// NQ1 is the default: hybrid post-quantum key exchange and signatures.
	NQ1 = "NQ-1"
	// NQ0 is a classical-only suite. It exists so the registry can show the
	// migration path and so downgrade attempts are refused by policy.
	NQ0 = "NQ-0"
)

var registry = map[string]Suite{
	NQ1: {
		ID:        NQ1,
		KEM:       "X25519 + ML-KEM-768 (hybrid)",
		Signature: "ML-DSA-65",
		AEAD:      "AES-256-GCM",
		KDF:       "HKDF-SHA-256",
		Status:    Active,
		Note:      "NIST FIPS 203 and FIPS 204. Hybrid so that a flaw in either KEM alone does not expose the key.",
	},
	NQ0: {
		ID:        NQ0,
		KEM:       "X25519",
		Signature: "Ed25519",
		AEAD:      "AES-256-GCM",
		KDF:       "HKDF-SHA-256",
		Status:    Rejected,
		Note:      "Classical only. A large quantum computer could break X25519 and Ed25519, and recorded traffic can be attacked later. Refused by policy.",
	},
}

// Get returns the suite with the given ID.
func Get(id string) (Suite, error) {
	s, ok := registry[id]
	if !ok {
		return Suite{}, fmt.Errorf("unknown cryptographic suite %q", id)
	}
	return s, nil
}

// Default returns the suite used for all new data.
func Default() Suite { return registry[NQ1] }

// CheckForNewData returns an error unless the suite may be used to create or
// accept new data.
func CheckForNewData(id string) error {
	s, err := Get(id)
	if err != nil {
		return err
	}
	if s.Status != Active {
		return fmt.Errorf("suite %s is %s and cannot be used for new data", s.ID, s.Status)
	}
	return nil
}

// All lists every known suite, sorted by ID.
func All() []Suite {
	out := make([]Suite, 0, len(registry))
	for _, s := range registry {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
