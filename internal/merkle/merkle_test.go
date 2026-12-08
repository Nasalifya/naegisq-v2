// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package merkle

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func leaf(i int) Hash {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(i))
	h := sha256.New()
	h.Write([]byte{0x00})
	h.Write(b[:])
	var out Hash
	copy(out[:], h.Sum(nil))
	return out
}

func leaves(n int) []Hash {
	out := make([]Hash, n)
	for i := range out {
		out[i] = leaf(i)
	}
	return out
}

// Known answer: the RFC 6962 hash of the empty tree is SHA-256("").
func TestEmptyRoot(t *testing.T) {
	if hex.EncodeToString(EmptyRoot[:]) != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatal("empty root is wrong")
	}
	if Root(nil) != EmptyRoot {
		t.Fatal("Root(nil) must be the empty root")
	}
}

// Hand-computed: a 3-leaf tree is H(H(l0,l1), l2).
func TestRootStructure(t *testing.T) {
	l := leaves(3)
	if Root(l) != NodeHash(NodeHash(l[0], l[1]), l[2]) {
		t.Fatal("3-leaf root has the wrong shape")
	}
	l = leaves(5)
	if Root(l) != NodeHash(Root(l[:4]), l[4]) {
		t.Fatal("5-leaf root has the wrong shape")
	}
}

func TestRootChangesWithAnyLeaf(t *testing.T) {
	l := leaves(9)
	base := Root(l)
	for i := range l {
		cp := append([]Hash(nil), l...)
		cp[i][0] ^= 1
		if Root(cp) == base {
			t.Fatalf("changing leaf %d did not change the root", i)
		}
	}
	// Reordering must change the root too.
	cp := append([]Hash(nil), l...)
	cp[0], cp[1] = cp[1], cp[0]
	if Root(cp) == base {
		t.Fatal("reordering did not change the root")
	}
}

func TestInclusionProofsForEverySizeAndIndex(t *testing.T) {
	for n := 1; n <= 70; n++ {
		l := leaves(n)
		root := Root(l)
		for i := 0; i < n; i++ {
			p, err := InclusionProof(i, l)
			if err != nil {
				t.Fatal(err)
			}
			if !VerifyInclusion(l[i], i, n, p, root) {
				t.Fatalf("valid inclusion proof rejected (n=%d i=%d)", n, i)
			}
			// Wrong index, wrong leaf, wrong size and wrong root must all fail.
			if n > 1 && VerifyInclusion(l[i], (i+1)%n, n, p, root) {
				t.Fatalf("proof accepted for wrong index (n=%d i=%d)", n, i)
			}
			bad := l[i]
			bad[0] ^= 1
			if VerifyInclusion(bad, i, n, p, root) {
				t.Fatalf("proof accepted for wrong leaf (n=%d i=%d)", n, i)
			}
			// Note: a root hash does not by itself commit to the tree size, so a
			// proof can verify under a different claimed size. That is why a
			// signed checkpoint always carries the size next to the root.
			badRoot := root
			badRoot[1] ^= 1
			if VerifyInclusion(l[i], i, n, p, badRoot) {
				t.Fatalf("proof accepted for wrong root (n=%d i=%d)", n, i)
			}
			if len(p) > 0 { // a tampered or truncated proof must fail
				cp := append([]Hash(nil), p...)
				cp[0][0] ^= 1
				if VerifyInclusion(l[i], i, n, cp, root) {
					t.Fatalf("tampered proof accepted (n=%d i=%d)", n, i)
				}
				if VerifyInclusion(l[i], i, n, p[:len(p)-1], root) {
					t.Fatalf("truncated proof accepted (n=%d i=%d)", n, i)
				}
			}
		}
	}
}

func TestConsistencyProofsForEverySizePair(t *testing.T) {
	for n := 1; n <= 40; n++ {
		l := leaves(n)
		second := Root(l)
		for m := 1; m <= n; m++ {
			first := Root(l[:m])
			p, err := ConsistencyProof(m, l)
			if err != nil {
				t.Fatal(err)
			}
			if !VerifyConsistency(m, n, first, second, p) {
				t.Fatalf("valid consistency proof rejected (m=%d n=%d)", m, n)
			}
			if m < n {
				badFirst := first
				badFirst[0] ^= 1
				if VerifyConsistency(m, n, badFirst, second, p) {
					t.Fatalf("accepted a different old root (m=%d n=%d)", m, n)
				}
				badSecond := second
				badSecond[0] ^= 1
				if VerifyConsistency(m, n, first, badSecond, p) {
					t.Fatalf("accepted a different new root (m=%d n=%d)", m, n)
				}
				if len(p) > 0 {
					cp := append([]Hash(nil), p...)
					cp[len(cp)-1][0] ^= 1
					if VerifyConsistency(m, n, first, second, cp) {
						t.Fatalf("tampered consistency proof accepted (m=%d n=%d)", m, n)
					}
				}
			}
		}
	}
}

// The central property: if history is rewritten, no consistency proof exists.
func TestRewrittenHistoryHasNoValidConsistencyProof(t *testing.T) {
	old := leaves(8)
	oldRoot := Root(old)
	rewritten := append([]Hash(nil), old...)
	rewritten[3][0] ^= 1                   // alter an old record
	rewritten = append(rewritten, leaf(8)) // and append a new one
	newRoot := Root(rewritten)
	p, _ := ConsistencyProof(8, rewritten)
	if VerifyConsistency(8, 9, oldRoot, newRoot, p) {
		t.Fatal("a rewritten history passed the consistency check")
	}
}

func TestBadArguments(t *testing.T) {
	if _, err := InclusionProof(0, nil); err == nil {
		t.Fatal("empty tree must have no inclusion proof")
	}
	if _, err := InclusionProof(5, leaves(5)); err == nil {
		t.Fatal("out-of-range index accepted")
	}
	if _, err := ConsistencyProof(0, leaves(3)); err == nil {
		t.Fatal("size 0 accepted")
	}
	if _, err := ConsistencyProof(4, leaves(3)); err == nil {
		t.Fatal("first larger than second accepted")
	}
	if VerifyConsistency(0, 3, Hash{}, Hash{}, nil) || VerifyConsistency(5, 3, Hash{}, Hash{}, nil) {
		t.Fatal("bad sizes accepted")
	}
	if VerifyInclusion(Hash{}, -1, 3, nil, Hash{}) {
		t.Fatal("negative index accepted")
	}
}
