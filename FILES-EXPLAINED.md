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

## Stage 3
- merkle.go: the Merkle tree. Every record is hashed; pairs of hashes are hashed together up to one root. Change any record and the root changes. An inclusion proof lets you show one record is in the tree with only ~log2(n) hashes; a consistency proof shows an older tree is a prefix of a newer one.
- log.go (in store): adds each transaction to the tree as it is accepted; signs checkpoints (size + root) with your author key; builds receipts; and verify re-checks everything.
- Why the size is signed with the root: a root hash alone does not fix how many records the tree has, so the signature covers both.
- scripts/smoke.sh: runs the whole program end to end, including a tampered receipt that must be rejected.

## Stage 4
- web.go: a tiny web server. It only READS the database and never holds a key. It refuses any request whose Host is not this computer (stops a website from talking to it through your browser), sets a strict Content-Security-Policy, and caps uploads at 1 MiB.
- static/index.html, app.js, style.css: the page. The script uses textContent, never innerHTML, so text in a transaction can never run as code.
- THREAT-MODEL.md: who might attack, what stops them, and which test proves it. Also lists honestly what is not built.
- DEMO-SCRIPT.md: what to say and type in a 3-minute video.

## Stage 5
- ledger.go: the money rules. Amounts are whole ngwee (integers, never decimals, so no rounding errors). Only the "bank" treasury can issue deposits, nobody can pay the treasury or themselves, and a payment bigger than the balance is refused. Replaying the log from the start always gives the same balances.
- log.go (in store): Accept() now checks the money rules inside the same database transaction that stores the payment, so two payments racing to spend the same money cannot both win. verify replays the whole ledger too.
- bank.go (in web): read-only endpoints for the app: /api/accounts, /api/activity and /api/tx. They never hold a key.
- static/index.html, style.css, app.js: the banking-style app (Home, Activity, Security, and a Security proof for each transaction). The page never builds HTML from data; it only sets text.
- scripts/demo.sh: one command that builds a throwaway demo, shows the rules refusing bad payments, seals and verifies the log, then tampers with a copy and shows verify catching it.
- scripts/preflight.sh, capture.sh, capture-code.sh, shot.ps1, gallery.sh: check the computer is ready, then take real screenshots of your own terminal, the app and your code, and put them in the README.
- docs/screenshots and docs/evidence: pictures of the running app, and the saved text output of the tests and the demo. All screenshots are real captures taken by the capture scripts; docs/PRESENTING.md explains how to retake them.
