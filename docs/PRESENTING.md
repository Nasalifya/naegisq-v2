# Presenting NAegisQ

The app screenshots in `docs/screenshots/` (01 to 12) were captured from the running app on the demo data
from `scripts/demo.sh`. Text output of the tests and the demo run is saved in `docs/evidence/`.
Screenshots of your own terminal and editor are in `docs/screenshots/real/` once you add them (checklist below).

## Run the full demo in one command (WSL / Linux)
```
cd ~/NAegisQ
bash scripts/demo.sh ./naegisq          # runs straight through
NQ_PAUSE=1 bash scripts/demo.sh ./naegisq   # waits for Enter after each step: ideal for screenshots and video
```
It uses its own throwaway folders (`demo-run`, `demo-run-tampered`) and never touches `naegisq-data`.
Then open two terminals:
```
cd demo-run          && ../naegisq serve --addr 127.0.0.1:8080   # healthy
cd demo-run-tampered && ../naegisq serve --addr 127.0.0.1:8081   # one amount edited by hand
```
Show `http://127.0.0.1:8080` then `http://127.0.0.1:8081`: **Log verified** against **Tampering detected**.

## Take real screenshots automatically (about 3 minutes)
```
cd ~/NAegisQ
bash scripts/capture.sh
```
Run it in Windows Terminal and leave the window in front. It runs the real commands, screenshots your actual terminal
window, shows the app in Edge (healthy and tampered, desktop and phone size), opens your code in VS Code and
screenshots it. Everything lands in `docs/screenshots/real/` and the README gallery is updated for you.
Then look at each image and commit: `git add docs README.md && git commit -m "Add real screenshots" && git push`.
If a step cannot capture (the script says which), use the manual checklist below for just that one.

## Manual checklist (fallback)
Terminal: Windows Terminal, font Cascadia Mono 16 pt, window about 110 columns. Screenshot with Win+Shift+S.
Save into `docs/screenshots/real/` with these names.

| File name | What to show |
|---|---|
| `terminal-1-tests.png` | `go test -race -count=1 ./...` finishing with all `ok` |
| `terminal-2-demo-rules.png` | `NQ_PAUSE=1 bash scripts/demo.sh ./naegisq` at step 5 (overspend and treasury refused) |
| `terminal-3-verify-ok.png` | the same run at step 7 (`OK: authorship record...`) |
| `terminal-4-tamper-caught.png` | step 9 (`PROBLEM: ... invalid signature` and `verification FAILED`) |
| `terminal-5-attack-tests.png` | `go test -race -v -run "Tamper\|Replay\|Overspend\|Treasury\|Racing\|Malformed\|Receipt" ./internal/...` |
| `browser-healthy-vs-tampered.png` | two browser windows side by side, :8080 and :8081 |

Code: open the folder in VS Code (`code ~/NAegisQ` from WSL), theme Dark Modern, font size 16, hide the minimap.
Use Ctrl+G to jump to a line, then Win+Shift+S.

| File name | File and lines |
|---|---|
| `code-ledger-rules.png` | `internal/ledger/ledger.go`, `Balances.Apply` (around lines 169 to 198) |
| `code-accept-transaction.png` | `internal/store/log.go`, `Accept` (lines 27 to 88) |
| `code-race-test.png` | `internal/store/ledger_test.go`, `TestRacingPaymentsCannotOverspend` (around line 147) |
| `github-repo.png` | the repository page on GitHub with the README and the green CI tick |

Check every screenshot for passphrases or key contents before you commit it. The demo passphrase is fine; your real one is not.

## Suggested 5-slide order
1. The problem: harvest now, decrypt later. Banks keep data for decades.
2. The app: `01-mobile-home.png`, `06-desktop-home.png`
3. Proof on every payment: `03-mobile-transaction-proof.png`, `09-desktop-receipt-check.png`
4. The attack and the catch: `11-desktop-TAMPERING-detected.png`, `terminal-4-tamper-caught.png`
5. The honest part: your test screenshots, `docs/evidence/benchmarks.txt`, and what is not built (`THREAT-MODEL.md`)
