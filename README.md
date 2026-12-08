# NAegisQ v2 (stages 1-2: crypto core, key vault, database)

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

## Stage 2: key vault, database and proof of authorship
| Piece | Choice |
|---|---|
| Private keys at rest | AES-256-GCM, key from passphrase via PBKDF2-HMAC-SHA-256 (600,000 rounds), 0600 files |
| Database | SQLite in one file, pure Go (no C compiler needed) |
| Replay defence | `UNIQUE(sender, nonce)` in the database, so it survives restarts |
| Authorship record | author, project, origin and creation time **signed with the author's ML-DSA-65 key** |
| Tamper check | `naegisq verify` re-checks that signature and every stored transaction |

Try it:
```
go build -o naegisq ./cmd/naegisq
./naegisq init                      # creates the database, the author key, the signed record
./naegisq user-add alice
./naegisq user-add bob
./naegisq pay --from alice --to bob --note "Transfer 5000 ZMW"
./naegisq list
./naegisq verify                    # exits non-zero if anything was altered
```
Set `NAEGISQ_PASSPHRASE` to skip the prompt (typed passphrases are visible on screen: a known limit).

**Author fingerprint:** `FILL-IN-AFTER-YOU-RUN-INIT`. Anyone holding a copy of the database can run
`naegisq verify` and compare the fingerprint it prints with this one. Editing the name in the database
breaks the signature; re-signing it with a different key changes the fingerprint.

## Try it (stage 1 demo)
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
- `internal/keystore` passphrase-encrypted private keys on disk
- `internal/store` SQLite database, signed authorship record, tamper check
- `internal/provenance` the author details compiled into the program
- `cmd/naegisq` demo CLI
- `bench` benchmarks

## Roadmap
2. (done) Encrypted key storage on disk, SQLite store, signed authorship record
3. Merkle-tree audit log with signed checkpoints and a `verify` command that detects tampering
4. Small web UI, single binary
5. Threat model, CI, demo video

## Honest limits
Tested by me. No third-party audit. PBKDF2 (not Argon2id) protects the keys at rest. Passphrase entry is visible on screen. Libraries: Go
standard library (`crypto/mlkem`, `crypto/hkdf`) and Cloudflare CIRCL (ML-DSA).
