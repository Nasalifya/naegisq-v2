# NAegisQ demo video: script (3 to 3.5 minutes)

**Before recording**
- Use a fresh folder: `mkdir ~/demo && cd ~/demo`, and copy `~/NAegisQ/naegisq` into it.
- Big terminal font (at least 18 pt), dark theme, window about 100 columns wide.
- Easiest: let a script record it. One time, in PowerShell: `winget install Gyan.FFmpeg`. Then in Ubuntu: `bash scripts/record.sh`. It puts the terminal on the left and the banking app on the right, plays the whole demo by itself in about 2 minutes, and saves an MP4 in your Videos folder. Add your voice afterwards in Clipchamp, or use `NQ_SPEED=1.5` for slower pauses.
- By hand: Win+G (Game Bar) or OBS, with the terminal and browser side by side.
- Passphrases are typed hidden, but still: never show `naegisq-data/keys/` contents on screen.
- Do one practice run. Delete the practice `naegisq-data` folder before the real take.

> **Shortcut:** `bash scripts/demo.sh ./naegisq` builds the whole demo (users, payments, rules, checkpoint,
> receipt and a tampered copy) in one go. Use it for a practice run or to prepare the two dashboards
> (healthy on :8080, tampered on :8081). See `docs/PRESENTING.md`.

## Before you present: 5-minute readiness check

1. `cd ~/NAegisQ && bash scripts/preflight.sh` : every line should say [ok] (lines marked [opt] are optional).
2. Build the demo once and look at both dashboards:
   ```
   bash scripts/demo.sh ./naegisq
   cd demo-run          && ../naegisq serve --addr 127.0.0.1:8080     # terminal 1
   cd demo-run-tampered && ../naegisq serve --addr 127.0.0.1:8081     # terminal 2
   ```
   Open `http://127.0.0.1:8080/?as=nasa` (healthy) and `http://127.0.0.1:8081/?as=nasa` (tampered) in two browser tabs.
3. Zoom the terminal (Ctrl+scroll) until the back of the room could read it, and close other windows and notifications.
4. Practise the 3 minutes once with a timer. Press Ctrl+C in both servers afterwards.
5. Have these open as a backup if the demo fails: the screenshots in `docs/screenshots/` and `docs/evidence/demo-run.txt`.

### If something goes wrong
| What happens | What to do |
|---|---|
| "address already in use" | `pkill -f 'naegisq serve'`, then start the server again |
| Browser says the site can't be reached | Check the server terminal is still running; use `127.0.0.1`, not `localhost` |
| Dashboard shows "Tampering detected" on the healthy one | Re-run `bash scripts/demo.sh ./naegisq` to rebuild a clean demo folder |
| Asked for a passphrase | For the demo folders it is `demo only passphrase` |
| Anything else breaks | Say so calmly and show the screenshots: the evidence is in the repository |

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

## Scene 3: my proof of authorship (1:00 to 1:30) terminal, then browser
Use your REAL database (the `naegisq-data` folder), not the demo folders:
```
./naegisq verify
./naegisq serve
```
Open `http://127.0.0.1:8080` and go to **Security**. Paste the fingerprint from your GitHub README into the box:
**Match**.
> "The database carries a signed record of who made it. The fingerprint is published on my GitHub, so anyone
> can check a copy against it. A thief can re-sign a copy with their own key, but then the fingerprint changes."

Stop this server (Ctrl+C) before the next scene.

## Scene 4: the app and the rules (1:30 to 2:10) terminal, then browser
Use the demo folder built by `bash scripts/demo.sh ./naegisq`:
```
cd demo-run
../naegisq balances
../naegisq pay --from nasa --to lifya --amount 5000000 --ref "Too much"
../naegisq pay --from nasa --to bank --amount 1 --ref "Nope"
../naegisq serve --addr 127.0.0.1:8080
```
Both payments are refused: overspending, and paying the treasury. In the browser open
`http://127.0.0.1:8080/?as=nasa`: show the balance, open **Activity**, tap one payment and show its **Security proof**
(signature valid, log entry, sealed by a checkpoint). Point out the clock icon on the newest payment: pending until the
next checkpoint.
> "Money is whole ngwee, only the treasury can create it, and the log refuses anything that would overdraw an account.
> Every payment carries its own post-quantum signature, and the page only reads: it never holds a key."

## Scene 5: the attack (2:10 to 2:50) second server, browser
`demo.sh` already made a copy with one amount edited directly in the database file. Start it on another port:
```
cd ../demo-run-tampered
../naegisq verify
../naegisq serve --addr 127.0.0.1:8081
```
`verify` prints `PROBLEM ... invalid signature` and `verification FAILED`. Open `http://127.0.0.1:8081/?as=nasa#/security`:
the red **Tampering detected** banner, then the changed transaction: **Signature does NOT match**.
> "Someone edits the database directly. They cannot re-sign it without the key, so the signature breaks, and so does
> the log."

## Scene 6: the receipt (2:50 to 3:10) browser
On the healthy server, open a transaction and choose **Download receipt**, then upload it under **Security, Check a
receipt**.
> "A receipt proves one transaction is in the signed log. Anyone can check it offline, without my database."
Upload an edited copy to show **NOT valid**.

## Scene 7: honest close (3:10 to 3:35)
> "This is a research prototype and has not been audited. It has no network layer yet, and records added after
> my last published checkpoint could be removed unnoticed, so checkpoints must be published. The code, the tests
> and the threat model are on my GitHub: Nasalifya, naegisq-v2."

## 60-second cut for the LinkedIn feed
Scenes 3 and 5 only, with a caption: "I signed my own database with a post-quantum key. Then I tried to tamper
with it. Here is what happened." Add the GitHub link in the first comment, not in the post.

## Questions to be ready for (and honest answers)
- *Is it production ready?* No. It is a research prototype, not audited.
- *Did you build it alone?* I designed it and I run and test it. I used Claude as an assistant for code,
  and I can explain every file. (Say what is true for you.)
- *Why hybrid?* Safe against a flaw in either algorithm, and what browsers and CDNs already deploy.
- *Why not a blockchain?* A single-writer Merkle log with published checkpoints gives tamper evidence with
  far less weight. The original anchored roots to an Ethereum test network; that could return as an option.
