# NAegisQ demo video: script (about 3 minutes)

**Before recording**
- Use a fresh folder: `mkdir ~/demo && cd ~/demo`, and copy `~/NAegisQ/naegisq` into it.
- Big terminal font (at least 18 pt), dark theme, window about 100 columns wide.
- Windows: record with Win+G (Game Bar) or OBS. Record the terminal and browser together.
- Passphrases are typed hidden, but still: never show `naegisq-data/keys/` contents on screen.
- Do one practice run. Delete the practice `naegisq-data` folder before the real take.

> **Shortcut:** `bash scripts/demo.sh ./naegisq` builds the whole demo (users, payments, rules, checkpoint,
> receipt and a tampered copy) in one go. Use it for a practice run or to prepare the two dashboards
> (healthy on :8080, tampered on :8081). See `docs/PRESENTING.md`.

## Scene 1: the problem (0:00 to 0:25) on camera or title slide
> "Today's encryption can be recorded now and broken later by a quantum computer. Banks keep data for decades,
> so that matters now. I built NAegisQ as my final-year project at ZCAS in 2025, before post-quantum was
> everywhere. This is the lighter rebuild."

## Scene 2: the crypto (0:25 to 1:00) terminal
```
./naegisq about
./naegisq demo
```
Narrate while it runs:
> "Signatures use ML-DSA-65 and key exchange is hybrid: X25519 plus ML-KEM-768, both NIST standards from 2024.
> Watch: a replay is rejected, an edited amount is rejected, an old recording is rejected, and a downgrade to
> classical-only crypto is refused."

Point out: the signature is 3,309 bytes against 64 for classical. "Post-quantum costs size, not speed."

## Scene 3: my proof of authorship (1:00 to 1:40) terminal, then browser
```
./naegisq init
./naegisq user-add nasa
./naegisq user-add lifya
./naegisq pay --from nasa --to lifya --note "Transfer 5000 ZMW"
./naegisq pay --from lifya --to nasa --note "Refund 120 ZMW"
./naegisq checkpoint
./naegisq serve
```
Open `http://127.0.0.1:8080`. Show the green **Log verified** banner. Paste the fingerprint from GitHub into the
box: **Match**.
> "The database carries a signed record of who made it. The fingerprint is published on my GitHub."

## Scene 4: the attack (1:40 to 2:25) second terminal, then browser
Press Ctrl+C on the server first, then run the edit, then start it again. Use any SQLite tool, or this:
```
python3 - <<'PY'
import sqlite3
c = sqlite3.connect("naegisq-data/naegisq.db")
c.execute("UPDATE transactions SET payload='Transfer 999999 ZMW' WHERE payload LIKE 'Transfer 5000%'")
c.commit()
PY
./naegisq verify
./naegisq serve
```
Show the red **Tampering detected** banner and the listed problem.
> "Someone edits the database directly. They cannot re-sign it without the key, so the signature breaks."

## Scene 5: the receipt (2:25 to 2:50) browser
Restore the original (or use a second clean folder), click **Receipt** on one row, then upload it under
**Check a receipt**.
> "A receipt proves one transaction is in the signed log. Anyone can check it offline, without my database."
Upload an edited copy to show **NOT valid**.

## Scene 6: honest close (2:50 to 3:15)
> "This is a research prototype and has not been audited. It has no network layer yet, and records added after
> my last published checkpoint could be removed unnoticed, so checkpoints must be published. The code, the tests
> and the threat model are on my GitHub: Nasalifya, naegisq-v2."

## 60-second cut for the LinkedIn feed
Scenes 3 and 4 only, with a caption: "I signed my own database with a post-quantum key. Then I tried to tamper
with it. Here is what happened." Add the GitHub link in the first comment, not in the post.

## Questions to be ready for (and honest answers)
- *Is it production ready?* No. It is a research prototype, not audited.
- *Did you build it alone?* I designed it and I run and test it. I used Claude as an assistant for code,
  and I can explain every file. (Say what is true for you.)
- *Why hybrid?* Safe against a flaw in either algorithm, and what browsers and CDNs already deploy.
- *Why not a blockchain?* A single-writer Merkle log with published checkpoints gives tamper evidence with
  far less weight. The original anchored roots to an Ethereum test network; that could return as an option.
