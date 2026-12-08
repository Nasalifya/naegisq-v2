# NAegisQ v2 (stage 1: crypto core)

By **Nasalifya Simbeye** (BSc Computer Science, ZCAS University). MIT licence.

A lighter rebuild of my final-year project, **NAegisQ**, a post-quantum security
framework for banking transactions. The original was presented and graded at ZCAS
University in 2025. This version keeps the idea and removes the heavy parts
(multiple servers, a full blockchain node) so that it runs on one laptop.

> **Status: research prototype. Not audited. Not for real money.**

## Why post-quantum, and why now
- A large quantum computer could break today's public-key crypto (RSA, ECC).
- Attackers can **record encrypted traffic now and decrypt it later**
  ("harvest now, decrypt later"). Banking data has a long shelf life.
- NIST published the first post-quantum standards in August 2024:
  **FIPS 203 (ML-KEM)** and **FIPS 204 (ML-DSA)**. NAegisQ uses both.

## What stage 1 does
| Piece | Choice | Why |
|---|---|---|
| Key exchange | X25519 **+** ML-KEM-768 (hybrid) | An attacker must break both |
| Signatures | ML-DSA-65 | Standardised post-quantum signatures |
| Encryption | AES-256-GCM, key from HKDF-SHA-256 | Standard, fast, authenticated |
| Crypto-agility | `internal/suite` registry | Swap or retire algorithms without rewriting the system |
| Replay defence | timestamp window + one-time nonce | Recorded transactions can't be re-sent |
| Downgrade defence | retired suites are refused | Nobody can force weaker crypto |

## Try it
```
go test ./...
go run ./cmd/naegisq suites
go run ./cmd/naegisq demo
go test ./bench -bench . -run xxx
```

## Measured costs (2-core cloud VM, your laptop will differ)
| Operation | Time |
|---|---|
| ML-DSA-65 sign | ~0.22 ms |
| ML-DSA-65 verify | ~0.08 ms |
| Hybrid encrypt + decrypt | ~0.24 ms |

| Size | Post-quantum | Classical |
|---|---|---|
| Signature | 3,309 B (ML-DSA-65) | 64 B (Ed25519) |
| Public key | 1,952 B | 32 B |
| KEM public key | 1,184 B (ML-KEM-768) | 32 B (X25519) |

Post-quantum security costs **bandwidth and storage**, not speed. That trade-off is
the main engineering lesson of the migration.

## Layout
- `internal/suite` registry of algorithms and their status (active / deprecated / rejected)
- `internal/identity` a user's three key pairs
- `internal/hybrid` hybrid encryption (Seal / Open)
- `internal/tx` signed transactions, verification, replay protection
- `cmd/naegisq` demo CLI
- `bench` benchmarks

## Roadmap
2. Encrypted key storage on disk, SQLite store
3. Merkle-tree audit log with signed checkpoints and a `verify` command that detects tampering
4. Small web UI, single binary
5. Threat model, CI, demo video

## Honest limits
Written with AI assistance and tested by me. No third-party audit. Libraries: Go
standard library (`crypto/mlkem`, `crypto/hkdf`) and Cloudflare CIRCL (ML-DSA).
