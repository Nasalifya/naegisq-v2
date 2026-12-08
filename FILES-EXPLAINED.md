# What every file does (so you can explain it)
- suite.go: a table of allowed algorithm bundles. Every message names its suite. To retire an algorithm you change one status.
- identity.go: makes a user: signing key (ML-DSA), receiving key (ML-KEM), second key (X25519). Sign() and Verify() live here.
- hybrid.go: Seal() encrypts to someone's public keys; Open() decrypts. Two key exchanges are mixed with HKDF into one AES key. Sender and suite are bound in as "associated data" so they can't be altered.
- tx.go: a transaction is JSON with id, sender, recipient, time, nonce, payload. Sign it; Verify checks sender, suite, time window, signature, then nonce (in that order).
- *_test.go: each attack is a test: tampering, replay, stale time, wrong recipient, downgrade, forged sender.
- cmd/naegisq/main.go: the demo you can run on camera.
- bench/bench_test.go: timing numbers for the README.
