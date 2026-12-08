// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package bench

import (
	"testing"
	"time"

	"github.com/nasalifya/naegisq/internal/hybrid"
	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/merkle"
	"github.com/nasalifya/naegisq/internal/tx"
)

func BenchmarkIdentityGenerate(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := identity.New("a"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSign(b *testing.B) {
	id, _ := identity.New("alice")
	t, _ := tx.New("alice", "bob", "Transfer 5000 ZMW", time.Now())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := tx.Sign(id, t); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkVerify(b *testing.B) {
	id, _ := identity.New("alice")
	t, _ := tx.New("alice", "bob", "Transfer 5000 ZMW", time.Now())
	s, _ := tx.Sign(id, t)
	msg, _ := s.Tx.CanonicalBytes()
	pub := id.Public()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !pub.Verify(msg, []byte("naegisq/tx/v1"), s.Signature) {
			b.Fatal("verify failed")
		}
	}
}

func BenchmarkSealOpen(b *testing.B) {
	alice, _ := identity.New("alice")
	bob, _ := identity.New("bob")
	msg := make([]byte, 256)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		env, err := hybrid.Seal(bob.Public(), alice.ID, msg)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := hybrid.Open(bob, alice.ID, env); err != nil {
			b.Fatal(err)
		}
	}
}

func benchLeaves(n int) []merkle.Hash {
	out := make([]merkle.Hash, n)
	for i := range out {
		out[i][0], out[i][1], out[i][2] = byte(i), byte(i>>8), byte(i>>16)
	}
	return out
}

func BenchmarkMerkleRoot10kLeaves(b *testing.B) {
	l := benchLeaves(10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		merkle.Root(l)
	}
}

func BenchmarkMerkleInclusionProof10kLeaves(b *testing.B) {
	l := benchLeaves(10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		merkle.InclusionProof(4321, l)
	}
}

func BenchmarkMerkleVerifyInclusion(b *testing.B) {
	l := benchLeaves(10000)
	root := merkle.Root(l)
	p, _ := merkle.InclusionProof(4321, l)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !merkle.VerifyInclusion(l[4321], 4321, len(l), p, root) {
			b.Fatal("verify failed")
		}
	}
}
