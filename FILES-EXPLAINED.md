# What every file does (so you can explain it)
- suite.go: a table of allowed algorithm bundles. Every message names its suite. To retire an algorithm you change one status.
- identity.go: makes a user: signing key (ML-DSA), receiving key (ML-KEM), second key (X25519). Sign() and Verify() live here.
- hybrid.go: Seal() encrypts to someone's public keys; Open() decrypts. Two key exchanges are mixed with HKDF into one AES key. Sender and suite are bound in as "associated data" so they can't be altered.
- tx.go: a transaction is JSON with id, sender, recipient, time, nonce, payload. Sign it; Verify checks sender, suite, time window, signature, then nonce (in that order).
- *_test.go: each attack is a test: tampering, replay, stale time, wrong recipient, downgrade, forged sender.
- cmd/naegisq/main.go: the demo you can run on camera.
- bench/bench_test.go: timing numbers for the README.

## Stage 2
- keystore.go: saves a private key to disk, locked with a passphrase. The passphrase is slowed down 600,000 times (PBKDF2) so guessing is expensive, then AES-256-GCM locks the file. Name and settings are bound in, so editing the file breaks it.
- store.go: the SQLite database. Tables: meta (author record), users, transactions. The author record is signed with your ML-DSA key, so changing your name in the database makes `verify` fail. Replay protection is a UNIQUE database rule, so it survives restarts.
- commands.go: the command-line commands init, user-add, pay, list, verify.
- store_test.go / keystore_test.go: tests for tampering, wrong passphrase, replay after restart, and altering the author name.
