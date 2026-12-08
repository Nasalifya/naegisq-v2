# NAegisQ v2 (crypto core, key vault, database, tamper-evident log, dashboard)

> Original 2025 final-year version (as graded): [github.com/Nasalifya/naegisq](https://github.com/Nasalifya/naegisq). This repository is the lighter 2026 rebuild.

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
./naegisq user-add nasa
./naegisq user-add lifya
./naegisq pay --from nasa --to lifya --note "Transfer 5000 ZMW"
./naegisq list
./naegisq verify                    # exits non-zero if anything was altered
```
Passphrases are typed hidden on a terminal (asked twice when new). `naegisq passwd` changes a key's passphrase without changing its fingerprint. `NAEGISQ_PASSPHRASE` skips the prompt for scripts.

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

## Stage 5: banking-style app and ledger rules
```
./naegisq init && ./naegisq seed-demo --dir demo-data && ./naegisq checkpoint --dir demo-data
./naegisq serve --dir demo-data
```
Payments now carry an amount in ngwee (ZMW). The log enforces the rules itself: only the `bank` treasury
can issue deposits, nobody can pay the treasury or themselves, and overspending is refused and never logged.
`pay --amount 250 --ref "Groceries"`, `deposit`, and `balances` are new. The web app has Home, Activity,
Security and a per-transaction **Security proof** (signature, log position, covering checkpoint). It is still
read-only: Send shows the command to run. The design is original (malachite and copper, a nod to the
Copperbelt) and is not affiliated with any bank.

## Stage 4: local dashboard
```
./naegisq serve        # http://127.0.0.1:8080
```
A single embedded page shows the **Log verified** / **Tampering detected** result, the signed author record
(with a box to compare the fingerprint you published), checkpoints, transactions, and a receipt checker.
It is **read-only and holds no keys**, listens on loopback only, checks the Host header against DNS
rebinding, sends a strict Content-Security-Policy, and writes data with `textContent` only.

See [THREAT-MODEL.md](THREAT-MODEL.md) for what is and is not defended, with the test behind each claim,
and [DEMO-SCRIPT.md](DEMO-SCRIPT.md) for a 3-minute demo.

<!-- real-screenshots-start -->
### Screenshots (taken on my own machine)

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

## Screenshots

Captured from the running app on the demo data (`scripts/demo.sh`). Saved text output of the tests and the demo is in
[docs/evidence](docs/evidence). See [docs/PRESENTING.md](docs/PRESENTING.md) for how to present it.

| Home | Transaction proof | Security |
|---|---|---|
| ![Home](docs/screenshots/01-mobile-home.png) | ![Proof](docs/screenshots/03-mobile-transaction-proof.png) | ![Security](docs/screenshots/04-mobile-security.png) |

| Healthy log | Tampering caught |
|---|---|
| ![Desktop home](docs/screenshots/06-desktop-home.png) | ![Tampering](docs/screenshots/11-desktop-TAMPERING-detected.png) |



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
- `internal/store` SQLite database, signed authorship record, Merkle log, checkpoints, receipts, tamper check
- `internal/web` the read-only dashboard (embedded static page and JSON API)
- `THREAT-MODEL.md`, `DEMO-SCRIPT.md`
- `internal/merkle` RFC 6962 Merkle tree with inclusion and consistency proofs
- `scripts/smoke.sh` end-to-end check of the built program
- `internal/provenance` the author details compiled into the program
- `cmd/naegisq` demo CLI
- `bench` benchmarks

## Roadmap
2. (done) Encrypted key storage on disk, SQLite store, signed authorship record
3. (done) Merkle-tree audit log, signed checkpoints, receipts, `verify`
4. (done) Local read-only dashboard in the same binary
5. (done) Threat model, CI. Demo video: recording is up to the author
6. Wire hybrid encryption into stored records; Argon2id; automatic checkpoint publishing

## Honest limits
Tested by me. No third-party audit. The log is single-writer SQLite, not a distributed system. PBKDF2 (not Argon2id) protects the keys at rest. Libraries: Go
standard library (`crypto/mlkem`, `crypto/hkdf`) and Cloudflare CIRCL (ML-DSA).
