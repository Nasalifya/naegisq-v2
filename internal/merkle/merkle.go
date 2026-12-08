// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package merkle implements the append-only Merkle tree of RFC 6962 (the one
// Certificate Transparency uses), with inclusion and consistency proofs.
//
//   - A root hash commits to every record in the log, in order.
//   - An INCLUSION proof shows one record is in the tree, using ~log2(n) hashes.
//   - A CONSISTENCY proof shows an older tree is a prefix of a newer one, i.e.
//     nothing was changed, removed or reordered, only added.
//
// Leaf and node hashes use different prefixes (0x00 and 0x01), so a leaf can
// never be passed off as an inner node.
package merkle

import (
	"crypto/sha256"
	"errors"
)

// Hash is a SHA-256 digest.
type Hash = [32]byte

// EmptyRoot is the root of a tree with no leaves.
var EmptyRoot = Hash(sha256.Sum256(nil))

// NodeHash combines two child hashes.
func NodeHash(l, r Hash) Hash {
	h := sha256.New()
	h.Write([]byte{0x01})
	h.Write(l[:])
	h.Write(r[:])
	var out Hash
	copy(out[:], h.Sum(nil))
	return out
}

// split returns the largest power of two strictly less than n (n >= 2).
func split(n int) int {
	k := 1
	for k<<1 < n {
		k <<= 1
	}
	return k
}

// Root computes the Merkle tree hash of the leaves, which must already be
// leaf hashes (prefix 0x00 applied by the caller).
func Root(leaves []Hash) Hash {
	switch len(leaves) {
	case 0:
		return EmptyRoot
	case 1:
		return leaves[0]
	}
	k := split(len(leaves))
	return NodeHash(Root(leaves[:k]), Root(leaves[k:]))
}

// InclusionProof returns the audit path for leaves[index] in the whole tree.
func InclusionProof(index int, leaves []Hash) ([]Hash, error) {
	if index < 0 || index >= len(leaves) {
		return nil, errors.New("merkle: index out of range")
	}
	return path(index, leaves), nil
}

func path(m int, d []Hash) []Hash {
	if len(d) == 1 {
		return nil
	}
	k := split(len(d))
	if m < k {
		return append(path(m, d[:k]), Root(d[k:]))
	}
	return append(path(m-k, d[k:]), Root(d[:k]))
}

// VerifyInclusion checks an inclusion proof (RFC 9162 section 2.1.3.2).
func VerifyInclusion(leaf Hash, index, size int, proof []Hash, root Hash) bool {
	if index < 0 || index >= size {
		return false
	}
	fn, sn := index, size-1
	r := leaf
	for _, p := range proof {
		if sn == 0 {
			return false
		}
		if fn&1 == 1 || fn == sn {
			r = NodeHash(p, r)
			if fn&1 == 0 {
				for fn&1 == 0 && fn != 0 {
					fn >>= 1
					sn >>= 1
				}
			}
		} else {
			r = NodeHash(r, p)
		}
		fn >>= 1
		sn >>= 1
	}
	return sn == 0 && r == root
}

// ConsistencyProof proves that the tree of the first m leaves is a prefix of
// the tree of all the leaves (RFC 6962 section 2.1.2).
func ConsistencyProof(m int, leaves []Hash) ([]Hash, error) {
	n := len(leaves)
	if m < 1 || m > n {
		return nil, errors.New("merkle: first tree size out of range")
	}
	return subproof(m, leaves, true), nil
}

func subproof(m int, d []Hash, b bool) []Hash {
	n := len(d)
	if m == n {
		if b {
			return nil
		}
		return []Hash{Root(d)}
	}
	k := split(n)
	if m <= k {
		return append(subproof(m, d[:k], b), Root(d[k:]))
	}
	return append(subproof(m-k, d[k:], false), Root(d[:k]))
}

// VerifyConsistency checks a consistency proof (RFC 9162 section 2.1.4.2).
func VerifyConsistency(first, second int, firstRoot, secondRoot Hash, proof []Hash) bool {
	if first < 1 || first > second {
		return false
	}
	if first == second {
		return len(proof) == 0 && firstRoot == secondRoot
	}
	if first&(first-1) == 0 { // first is a power of two
		proof = append([]Hash{firstRoot}, proof...)
	}
	if len(proof) == 0 {
		return false
	}
	fn, sn := first-1, second-1
	for fn&1 == 1 {
		fn >>= 1
		sn >>= 1
	}
	fr, sr := proof[0], proof[0]
	for _, c := range proof[1:] {
		if sn == 0 {
			return false
		}
		if fn&1 == 1 || fn == sn {
			fr = NodeHash(c, fr)
			sr = NodeHash(c, sr)
			if fn&1 == 0 {
				for fn&1 == 0 && fn != 0 {
					fn >>= 1
					sn >>= 1
				}
			}
		} else {
			sr = NodeHash(sr, c)
		}
		fn >>= 1
		sn >>= 1
	}
	return fr == firstRoot && sr == secondRoot && sn == 0
}
