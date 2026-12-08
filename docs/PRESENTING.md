# Presenting NAegisq

All screenshots in `docs/screenshots/real/` were taken on the author's own machine by `scripts/capture.sh` and
`scripts/capture-code.sh`. Text output of the tests, the benchmarks and a demo run is in `docs/evidence/`.
The author fingerprints in the screenshots belong to throwaway demo databases, not to the published one.

## Before you present (5 minutes)
1. `cd ~/NAegisQ && bash scripts/preflight.sh` (every line should say [ok]).
2. Build the demo once: `bash scripts/demo.sh ./naegisq`
3. Open two terminals:
   ```
   cd demo-run          && ../naegisq serve --addr 127.0.0.1:8080   # healthy
   cd demo-run-tampered && ../naegisq serve --addr 127.0.0.1:8081   # one amount edited by hand
   ```
   and two browser tabs: `http://127.0.0.1:8080/?as=nasa` and `http://127.0.0.1:8081/?as=nasa#/security`.
4. For your real database (the authorship moment) use `./naegisq serve` in the project folder instead.
5. Step-by-step mode for a live run or a recording: `NQ_PAUSE=1 bash scripts/demo.sh ./naegisq`
6. Full script, timings and a "if something goes wrong" table: `DEMO-SCRIPT.md`.

## Suggested 5-slide order
1. **The problem:** harvest now, decrypt later. Banks keep data for decades. (no screenshot)
2. **The app:** `app-desktop-home.png`, `app-mobile-home.png`
3. **Proof on every payment and the rules:** `app-desktop-activity.png`, `terminal-4-rules-refuse.png`, `code-1-ledger-rules.png`
4. **The attack and the catch:** `app-desktop-tampering-detected.png`, `terminal-6-tamper-caught.png`
5. **The honest part:** `terminal-1-tests.png`, `terminal-7-attack-tests.png`, `code-4-crypto-suite-config.png`, plus
   what is not built (`THREAT-MODEL.md`)

## Retaking or adding screenshots
```
bash scripts/capture.sh          # terminal and app screenshots (about 3 minutes)
bash scripts/capture-code.sh     # code and configuration screenshots in VS Code (about 1 minute)
```
Run them in Windows Terminal with the window in front, maximised, and the text zoomed (Ctrl+scroll). They save to
`docs/screenshots/real/` and refresh the README gallery. Check every image for anything private, then
`git add docs README.md && git commit -m "Update screenshots" && git push`.
If a step cannot capture, take that one by hand with Win+Shift+S and save it under the same file name.
