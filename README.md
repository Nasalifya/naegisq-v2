# NAegisQ v2: post-quantum banking security in one Go program

[![CI](https://github.com/Nasalifya/naegisq-v2/actions/workflows/ci.yml/badge.svg)](https://github.com/Nasalifya/naegisq-v2/actions)

> Original 2025 final-year version, as graded: [github.com/Nasalifya/naegisq](https://github.com/Nasalifya/naegisq). This repository is the lighter 2026 rebuild.

By **Nasalifya Simbeye** (BSc Computer Science, ZCAS University). MIT licence.

NAegisQ signs every banking transaction with a post-quantum signature (ML-DSA-65), records it in a tamper-evident
log, and shows the result in a banking-style app that tells you plainly whether the data can still be trusted.
The 2025 original needed PostgreSQL, a blockchain test network and several servers. This version keeps the idea and
removes the heavy parts: **one Go binary and one SQLite file**, running on a laptop.

> **Status: research prototype. Not audited. Not for real money.**

![Home](docs/screenshots/real/app-desktop-home.png)

## Quick start
```
go build -o naegisq ./cmd/naegisq
bash scripts/demo.sh ./naegisq          # builds a demo, shows rules refusing bad payments, then catches a tampered copy
cd demo-run && ../naegisq serve         # open http://127.0.0.1:8080/?as=nasa
```
Demo passphrase: `demo only passphrase`. Requires Go 1.24+ (and `python3` for the tamper step). No C compiler needed.

## Why post-quantum, and why now
- A large quantum computer could break today's public-key crypto (RSA, ECC).
- Attackers can **record encrypted traffic now and decrypt it later** ("harvest now, decrypt later").
  Banking data has a long shelf life.
- NIST published the first post-quantum standards in August 2024: **FIPS 203 (ML-KEM)** and **FIPS 204 (ML-DSA)**.
  NAegisQ uses both.

## Stage 1: crypto core
| Piece | Choice | Why |
|---|---|---|
| Key exchange | X25519 **+** ML-KEM-768 (hybrid) | An attacker must break both |
| Signatures | ML-DSA-65 | Standardised post-quantum signatures |
| Encryption | AES-256-GCM, key from HKDF-SHA-256 | Standard, fast, authenticated |
| Crypto-agility | `internal/suite` registry | Swap or retire algorithms without rewriting the system |
| Replay defence | timestamp window + one-time nonce | Recorded transactions can't be re-sent |
| Downgrade defence | retired suites are refused | Nobody can force weaker crypto |

The hybrid key exchange is a tested library with a demo (`naegisq demo`). It is **not yet used to encrypt stored
records**; see Honest limits.

## Stage 2: key vault, database and proof of authorship
| Piece | Choice |
|---|---|
| Private keys at rest | AES-256-GCM, key from passphrase via PBKDF2-HMAC-SHA-256 (600,000 rounds), 0600 files |
| Database | SQLite in one file, pure Go (no C compiler needed) |
| Replay defence | `UNIQUE(sender, nonce)` in the database, so it survives restarts |
| Authorship record | author, project, origin and creation time **signed with the author's ML-DSA-65 key** |
| Tamper check | `naegisq verify` re-checks that signature, every stored transaction, the log and the ledger |

```
./naegisq init                      # creates the database, the author key, the signed record
./naegisq user-add nasa
./naegisq user-add lifya
./naegisq verify                    # exits non-zero if anything was altered
```
Passphrases are typed hidden on a terminal (asked twice when new). `naegisq passwd` changes a key's passphrase without
changing its fingerprint. `NAEGISQ_PASSPHRASE` skips the prompt for scripts.

**Author fingerprint:** `fed5d1cfc43db4487dd28fab`. Anyone holding a copy of the database can run
`naegisq verify` and compare the fingerprint it prints with this one. Editing the name in the database
breaks the signature; re-signing it with a different key changes the fingerprint.

## Stage 3: tamper-evident audit log
Every accepted transaction is also appended to an **append-only Merkle tree**, the same structure
Certificate Transparency uses (RFC 6962). The author signs **checkpoints** (size + root), so:

| If someone... | ...this catches it |
|---|---|
| edits a stored transaction | its signature and its log entry no longer match |
| deletes or reorders records | the log's root no longer matches the signed checkpoint |
| deletes the newest records | a checkpoint of a larger size exists, so the shrunken log is flagged |
| forges a checkpoint | the author's ML-DSA-65 signature fails |

```
./naegisq checkpoint                       # sign the current log state with the author key
./naegisq list                             # shows each transaction's id
./naegisq receipt <id> --out receipt.json  # portable proof that one transaction is in the log
./naegisq check-receipt receipt.json       # anyone can check it offline, no database needed
./naegisq verify
```
A receipt carries a ~log2(n)-hash proof: 20 hashes (640 bytes) for a million transactions.

**Publish your checkpoints.** A checkpoint only protects you once it exists somewhere an attacker cannot
silently edit (a GitHub release, a post). Records added after the last published checkpoint can still be
removed without trace until the next one. Run `checkpoint` after each batch of transactions.

## Stage 4: local, read-only web app
```
./naegisq serve        # http://127.0.0.1:8080
```
A single embedded page, served by the same binary. It is **read-only and holds no keys**, listens on loopback only,
checks the Host header against DNS rebinding, sends a strict Content-Security-Policy, and writes data with
`textContent` only.

## Stage 5: banking-style app and ledger rules
Payments carry an amount in ngwee (ZMW). The log enforces the rules itself:
- only the `bank` treasury can issue deposits,
- nobody can pay the treasury or themselves,
- overspending is refused and never logged, even when two payments race to spend the same money.

```
./naegisq deposit --to nasa --amount 500.00 --ref "Opening deposit"     # signed as the treasury
./naegisq pay --from nasa --to lifya --amount 250.00 --ref "Groceries"
./naegisq balances
./naegisq seed-demo --dir demo-data      # a ready-made demo: 5 accounts, 15 payments over 9 days
```
The app has **Home** (balance, money in and out, recent activity), **Activity** (search and filters), **Security**
(log verified or tampering detected, author fingerprint check, checkpoints, receipt checker) and a per-transaction
**Security proof**: signature valid, log position, and whether a signed checkpoint covers it. Send shows the
command to run, because signing happens on the command line. The design is original (malachite green and copper, a
nod to the Copperbelt) and is not affiliated with any bank.

## Screenshots
All taken on my own machine, running the demo data from `scripts/demo.sh`. The author fingerprints shown in them
belong to the throwaway demo databases, not to the fingerprint published above for my real database.

<!-- real-screenshots-start -->
**The app**

![Activity](docs/screenshots/real/app-desktop-activity.png)  
*Activity*

![Home (desktop)](docs/screenshots/real/app-desktop-home.png)  
*Home (desktop)*

![Security: log verified](docs/screenshots/real/app-desktop-security.png)  
*Security: log verified*

![Tampering detected](docs/screenshots/real/app-desktop-tampering-detected.png)  
*Tampering detected*

![Activity (phone)](docs/screenshots/real/app-mobile-activity.png)  
*Activity (phone)*

![Home (phone)](docs/screenshots/real/app-mobile-home.png)  
*Home (phone)*

![Tampering detected (phone)](docs/screenshots/real/app-mobile-tampering.png)  
*Tampering detected (phone)*

**Terminal**

![All tests pass (-race)](docs/screenshots/real/terminal-1-tests.png)  
*All tests pass (-race)*

![Create the database](docs/screenshots/real/terminal-2-create.png)  
*Create the database*

![Balances](docs/screenshots/real/terminal-3-balances.png)  
*Balances*

![Overspending and paying the treasury are refused](docs/screenshots/real/terminal-4-rules-refuse.png)  
*Overspending and paying the treasury are refused*

![verify: everything checks out](docs/screenshots/real/terminal-5-verify-ok.png)  
*verify: everything checks out*

![verify: tampering caught](docs/screenshots/real/terminal-6-tamper-caught.png)  
*verify: tampering caught*

![Every attack is a test](docs/screenshots/real/terminal-7-attack-tests.png)  
*Every attack is a test*

**Code**

![The money rules](docs/screenshots/real/code-1-ledger-rules.png)  
*The money rules*

![Accepting a payment](docs/screenshots/real/code-2-accept-transaction.png)  
*Accepting a payment*

![Two payments racing to spend the same money](docs/screenshots/real/code-3-race-test.png)  
*Two payments racing to spend the same money*

![Crypto settings: allowed algorithm bundles (NQ-1 active, NQ-0 rejected)](docs/screenshots/real/code-4-crypto-suite-config.png)  
*Crypto settings: allowed algorithm bundles (NQ-1 active, NQ-0 rejected)*

![Key vault settings: 600,000 PBKDF2 iterations](docs/screenshots/real/code-5-keystore-settings.png)  
*Key vault settings: 600,000 PBKDF2 iterations*

![CI: vet and race tests on Linux and Windows](docs/screenshots/real/code-6-ci-workflow.png)  
*CI: vet and race tests on Linux and Windows*

![.gitignore: keys and databases are never committed](docs/screenshots/real/code-7-gitignore.png)  
*.gitignore: keys and databases are never committed*

![Dependencies: go.mod](docs/screenshots/real/code-8-go-mod.png)  
*Dependencies: go.mod*

<!-- real-screenshots-end -->

## Evidence and demo
- Saved output of the tests, the benchmarks and a full demo run: [docs/evidence](docs/evidence)
- What is and is not defended, with the test behind each claim: [THREAT-MODEL.md](THREAT-MODEL.md)
- A 3-minute demo script and readiness checklist: [DEMO-SCRIPT.md](DEMO-SCRIPT.md)
- How to present it and take your own screenshots: [docs/PRESENTING.md](docs/PRESENTING.md)
- What every file does, in plain words: [FILES-EXPLAINED.md](FILES-EXPLAINED.md)

## Try the crypto demo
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
- `cmd/naegisq` the command-line program (init, pay, deposit, balances, verify, checkpoint, receipt, serve, ...)
- `internal/suite` registry of algorithms and their status (active / deprecated / rejected)
- `internal/identity` a user's three key pairs
- `internal/hybrid` hybrid encryption (Seal / Open), a library and demo
- `internal/tx` signed transactions, verification, replay protection
- `internal/ledger` the money rules: amounts in ngwee, treasury, no overdrafts
- `internal/keystore` passphrase-encrypted private keys on disk
- `internal/merkle` RFC 6962 Merkle tree with inclusion and consistency proofs
- `internal/store` SQLite database, signed authorship record, Merkle log, checkpoints, receipts, tamper check
- `internal/web` the read-only app: embedded static page and JSON API (`/api/accounts`, `/api/activity`, `/api/tx`, ...)
- `internal/provenance` the author details compiled into the program
- `bench` benchmarks
- `scripts` `smoke.sh` (end-to-end check), `demo.sh` (the demo), `preflight.sh`, `capture.sh` and `capture-code.sh` (screenshots)
- `docs` screenshots and saved evidence

## Roadmap
1. (done) Crypto core: hybrid KEM, ML-DSA-65 signatures, algorithm registry, replay and downgrade defence
2. (done) Encrypted key storage, SQLite store, signed authorship record
3. (done) Merkle-tree audit log, signed checkpoints, receipts, `verify`
4. (done) Local read-only web app in the same binary
5. (done) Ledger rules, banking-style app, threat model, CI
6. Next: wire hybrid encryption into stored records; Argon2id for the key vault; automatic checkpoint publishing

## Honest limits
- Tested by me. No third-party audit.
- Hybrid encryption (X25519 + ML-KEM-768) is implemented and tested but is **not yet used to encrypt stored
  transactions**. Signatures (ML-DSA-65), the log and the ledger are in use today.
- No network protocol or user logins: users are key pairs, and signing happens on the command line.
- The log is single-writer SQLite, not a distributed system. Checkpoints only protect you once you publish them.
- PBKDF2 (not Argon2id) protects the keys at rest.
- Not real money: no fees, reversals, or settlement.
- Libraries: Go standard library (`crypto/mlkem`, `crypto/hkdf`, `crypto/pbkdf2`), Cloudflare CIRCL (ML-DSA) and
  ncruces go-sqlite3.
