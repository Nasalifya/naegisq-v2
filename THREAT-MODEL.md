# NAegisQ v2: threat model

Author: Nasalifya Simbeye. Status: research prototype, not audited. This document says what the
project defends against, what it does not, and which test proves each claim.

## What is being protected
| Asset | Why it matters |
|---|---|
| Author key (ML-DSA-65) | It signs the authorship record and every checkpoint. If stolen, someone can sign as the author. |
| User keys | Each signs that user's transactions. |
| Transaction integrity and origin | A transaction must be provably from its sender and unchanged. |
| Log history | Past records must not be quietly changed, removed or reordered. |
| Authorship claim | A copy of the database must show who really created it. |

## Who might attack, and how this project responds
| # | Attacker | Attack | Defence | Proof in the tests | What is left over |
|---|---|---|---|---|---|
| 1 | Anyone who changes a stored transaction | Edit the amount or recipient | Each transaction carries an ML-DSA-65 signature over its canonical bytes; the log stores a leaf hash of content plus signature | `TestRewritingARecordAndItsLogEntryIsStillCaught`, `TestAlteringAnyFieldBreaksTheSignature` | None for transactions inside a published checkpoint |
| 2 | Attacker with write access to the database file | Delete or reorder records | Merkle root over the log; checkpoints sign size and root | `TestDeletingTheNewestRecordIsCaughtByACheckpoint`, `TestDeletingAMiddleRecordAndRenumberingIsCaught`, `TestDeletingWithoutRenumberingLeavesAGap` | **Records after the last checkpoint can be removed without trace.** Publish checkpoints often |
| 3 | Same attacker | Insert a record that skips the log | Count of stored transactions must equal log entries | `TestInsertingARecordBehindTheLogIsCaught` | Same as above |
| 4 | Same attacker | Forge a checkpoint | The checkpoint is signed with the author key | `TestForgingACheckpointRootIsCaught` | Needs the author key to defeat |
| 5 | Someone who copies the database and claims it | Rename the author, or re-sign the record with their own key | The authorship record is signed; the real author's key fingerprint is published in the README | `TestChangingTheAuthorNameIsDetected`, `TestAThiefsResignedReceiptShowsADifferentFingerprint` | A signature alone proves nothing: **people must compare the fingerprint** with the published one. The dashboard has a box for this |
| 6 | Attacker who replays a captured transaction | Send it again | Timestamp window plus a unique (sender, nonce) rule stored in the database | `TestReplayIsRejected`, `TestReplayIsRejectedAndSurvivesRestart` | Relies on the sender's clock being roughly right |
| 7 | Attacker who steals a key file | Guess the passphrase offline | AES-256-GCM, PBKDF2-HMAC-SHA-256 at 600,000 rounds, minimum 10 characters, tamper-bound settings | `TestWrongPassphraseFails`, `TestTamperingIsDetected` (keystore) | PBKDF2 is weaker than Argon2id against GPUs. A weak passphrase is still weak |
| 8 | Attacker who downgrades the algorithms | Force classical-only crypto | Suite registry: the classical-only suite is `rejected` | `TestRetiredSuiteIsRefused`, `TestClassicalOnlySuiteIsRefused` | Only suites in the registry exist; there is no negotiation protocol yet |
| 9 | A hostile web page | Talk to the local dashboard through the user's browser (DNS rebinding) | The server binds to loopback only, and every request's Host header must be loopback | `TestHostHeaderMustBeLoopback`, `TestIsLoopbackAddr` | None known |
| 10 | Stored text carrying script | Make a payload that runs in the dashboard | Strict Content-Security-Policy, no inline script, DOM written with `textContent` only | `TestSecurityHeaders`, `TestStaticPageHasNoInlineScriptOrOutsideResources`, and a payload containing a script tag in `setup` | None known |
| 11 | Someone uploading a forged receipt | Claim a transaction is in the log | The receipt is checked offline: sender signature, inclusion proof, checkpoint signature | `TestAlteredReceiptsAreRejected`, `TestReceiptRoundTripThroughTheAPI` | A thief's own re-signed receipt verifies but shows a different fingerprint (see 5) |
| 12 | Anyone sending oversized or malformed input | Exhaust memory, crash the parser | 1 MiB body cap, strict JSON decoding, server timeouts | `TestReceiptForUnknownIDAndGarbageBodies` | No rate limiting (the server is local only) |

## Why post-quantum, and what "hybrid" buys
- **Harvest now, decrypt later:** an attacker can record encrypted traffic today and decrypt it when a
  large quantum computer exists. Banking data stays sensitive for decades, so key exchange is the urgent part.
- **Hybrid key exchange:** X25519 and ML-KEM-768 run together and their secrets are combined with HKDF. An
  attacker must break both. This guards against a flaw in the newer algorithm as well as against quantum attacks.
- **Signatures:** ML-DSA-65 (FIPS 204). Signature forgery is a future-and-ongoing risk rather than a
  recording risk, but long-lived records (this log) need signatures that stay trustworthy.
- **Crypto-agility:** every message names its suite (`internal/suite`). Retiring an algorithm means changing
  one registry entry and adding a new suite, not rewriting the system.
- **Standards, as I understand them (check the current NIST pages before quoting dates):** NIST published
  FIPS 203 (ML-KEM), FIPS 204 (ML-DSA) and FIPS 205 (SLH-DSA) in August 2024. NIST has also published a draft
  plan to phase out today's RSA and elliptic-curve algorithms over the coming decade. I present it as a
  direction, not a deadline.

## What is NOT built (be honest about these)
- **No network protocol.** There is no TLS or server-to-server channel. The hybrid encryption exists as a tested
  library and demo (`naegisq demo`) but is not yet wired into stored transactions or the CLI.
- **No user authentication or sessions.** Users are key pairs; there are no logins.
- **No key rotation or revocation.** Losing or leaking a key means starting a new one by hand.
- **No distributed consensus.** The original used an Ethereum test network for anchoring; this version is a
  single-writer log whose roots you publish yourself.
- **Single author key.** If it is stolen, the thief can sign checkpoints. Keep it offline and backed up.
- **Local clock.** Transaction times are the signer's claim, not a trusted time source.
- **Side channels and memory attacks.** Malware that reads process memory or keystrokes defeats everything here.
- **No external audit.** Libraries: Go standard library (`crypto/mlkem`, `crypto/hkdf`, `crypto/pbkdf2`),
  Cloudflare CIRCL (ML-DSA), ncruces go-sqlite3. Their security is their authors' work, not mine.

## Planned
Argon2id for key files; rate and size limits if the dashboard is ever exposed; external consistency witnesses
(publish checkpoints automatically to a public place); wiring the hybrid encryption into stored records.


## Stage 5 additions: ledger attacks

| Attack | Defence | Test |
|---|---|---|
| Forged deposit (a customer mints money) | Only `bank` may deposit | store ledger tests: treasury-only deposits |
| Overdraft | Balance replayed inside the DB transaction; refused, not logged | overspend refused and not logged |
| Racing payments spending the same balance | Immediate transactions on a single connection | two-connection race: exactly one winner |
| Malformed or ambiguous payment | JSON-looking invalid payloads refused | malformed JSON refused |
| Ledger violation inserted with raw SQL | `verify` replays the ledger and reports it | VerifyAll flags a ledger violation |

Not built: real money, fees, reversals, or a signing UI in the browser.
