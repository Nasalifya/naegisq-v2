#!/usr/bin/env bash
# Takes REAL screenshots of your own terminal, the running app (in Edge) and your code (in VS Code),
# and saves them to docs/screenshots/real/. Run it from the project folder, in Windows Terminal:
#   bash scripts/capture.sh
# Tips: make the terminal window the size you want first (maximised is fine), zoom the text with
# Ctrl+scroll so it is easy to read, and do not click other windows while it runs (about 3 minutes).
set -u
export PATH=$PATH:/usr/local/go/bin
cd "$(dirname "$0")/.."
ROOT=$PWD
OUT=$ROOT/docs/screenshots/real
mkdir -p "$OUT"
bash scripts/preflight.sh || exit 1
echo; read -r -p "Press Enter to start. Leave this window in front until it finishes. " _

# --- helpers --------------------------------------------------------------------------------------
WTEMP=""
if command -v powershell.exe >/dev/null 2>&1; then
  WTEMP=$(wslpath "$(cmd.exe /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")
  cp scripts/shot.ps1 "$WTEMP/nq-shot.ps1"
fi
CAUGHT=0; FAILED=0
shot() { # shot <name>: screenshot of the window that is in front (this terminal)
  local name=$1
  [ -z "$WTEMP" ] && { echo "   (no powershell.exe: take '$name' by hand with Win+Shift+S)"; return; }
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(wslpath -w "$WTEMP/nq-shot.ps1")" -Out "$(wslpath -w "$OUT/$name.png")" >/dev/null 2>"$WTEMP/nq-shot.err"
  if [ -s "$OUT/$name.png" ]; then CAUGHT=$((CAUGHT+1)); else FAILED=$((FAILED+1)); echo "   could not capture $name: $(head -c 200 "$WTEMP/nq-shot.err")"; fi
}
PROMPT="$(whoami)@$(hostname):~/NAegisQ\$"
run() { # run <screenshot-name> <command...>: show a prompt, run it for real, then screenshot
  local name=$1; shift
  clear; printf '%s %s\n' "$PROMPT" "${*//$NQ/./naegisq}"; "$@"; local rc=$?; sleep 1; shot "$name"; return $rc
}
runsh() { # runsh <screenshot-name> <shell line>: same, for a line with a pipe
  local name=$1; shift
  clear; printf '%s %s\n' "$PROMPT" "$*"; bash -c "$*"; sleep 1; shot "$name"
}
export NAEGISQ_PASSPHRASE="demo only passphrase"
D=$ROOT/demo-capture; rm -rf "$D" "$D-tampered"; mkdir -p "$D"
NQ=$ROOT/naegisq

# --- terminal ------------------------------------------------------------------------------------
run terminal-1-tests go test -race -count=1 ./...
cd "$D"
run terminal-2-create "$NQ" init
"$NQ" seed-demo >/dev/null
run terminal-3-balances "$NQ" balances
clear; printf '%s %s\n' "$PROMPT" "./naegisq pay --from nasa --to lifya --amount 5000000 --ref 'Too much'"; "$NQ" pay --from nasa --to lifya --amount 5000000 --ref "Too much"
printf '%s %s\n' "$PROMPT" "./naegisq pay --from nasa --to bank --amount 1 --ref Nope"; "$NQ" pay --from nasa --to bank --amount 1 --ref "Nope"; sleep 1; shot terminal-4-rules-refuse
"$NQ" checkpoint >/dev/null
"$NQ" pay --from nasa --to lifya --amount 75.00 --ref "Airtime" >/dev/null
run terminal-5-verify-ok "$NQ" verify
cd "$ROOT"; cp -r "$D" "$D-tampered"
python3 - "$D-tampered/naegisq-data/naegisq.db" <<'PY'
import sqlite3, sys
c = sqlite3.connect(sys.argv[1])
row = c.execute("select id, payload from transactions where payload like '%amount_minor%' order by ts limit 1 offset 2").fetchone()
c.execute("update transactions set payload=? where id=?", (row[1].replace('"amount_minor":', '"amount_minor":9'), row[0])); c.commit()
PY
cd "$D-tampered"
run terminal-6-tamper-caught "$NQ" verify
cd "$ROOT"
runsh terminal-7-attack-tests "go test -race -count=1 -v -run 'Tamper|Replay|Overspend|Treasury|Racing|Malformed|Receipt' ./internal/store ./internal/tx | grep -E '^(--- |ok )'"

# --- the app in a browser (Edge headless, real rendering) ----------------------------------------
clear; echo "Starting the two dashboards..."
(cd "$D" && "$NQ" serve --addr 127.0.0.1:8080 >/dev/null 2>&1 &)
(cd "$D-tampered" && "$NQ" serve --addr 127.0.0.1:8081 >/dev/null 2>&1 &)
sleep 2
EDGE=""; for c in "/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" "/mnt/c/Program Files/Microsoft/Edge/Application/msedge.exe" "/mnt/c/Program Files/Google/Chrome/Application/chrome.exe"; do [ -x "$c" ] && EDGE=$c && break; done
web() { # web <name> <width> <height> <scale> <url>
  [ -z "$EDGE" ] && { echo "   (no browser found: take $1 by hand)"; return; }
  local prof; prof=$(wslpath -w "$WTEMP/nq-browser-profile")
  "$EDGE" --headless=new --disable-gpu --hide-scrollbars --user-data-dir="$prof" --force-device-scale-factor="$4" \
    --window-size="$2,$3" --virtual-time-budget=6000 --screenshot="$(wslpath -w "$OUT/$1.png")" "$5" >/dev/null 2>&1
  if [ -s "$OUT/$1.png" ]; then CAUGHT=$((CAUGHT+1)); echo "   saved $1"; else FAILED=$((FAILED+1)); echo "   could not capture $1 (is http://127.0.0.1:8080 reachable from Windows?)"; fi
}
H=http://127.0.0.1:8080/?as=nasa; T=http://127.0.0.1:8081/?as=nasa
web app-desktop-home 1280 900 1 "$H#/home"
web app-desktop-activity 1280 1000 1 "$H#/activity"
web app-desktop-security 1280 1500 1 "$H#/security"
web app-desktop-tampering-detected 1280 1100 1 "$T#/security"
web app-mobile-home 390 900 2 "$H#/home"
web app-mobile-activity 390 1300 2 "$H#/activity"
web app-mobile-tampering 390 1400 2 "$T#/security"
{ pkill -f "naegisq serve"; } >/dev/null 2>&1

# --- code in VS Code -----------------------------------------------------------------------------
if command -v code >/dev/null && [ -n "$WTEMP" ]; then
  clear; echo "Opening VS Code. Do not click anything for about 30 seconds."
  codeshot() { code -r -g "$ROOT/$2:$3" "$ROOT/$2" >/dev/null 2>&1; sleep 7; shot "$1"; }
  codeshot code-1-ledger-rules internal/ledger/ledger.go 170
  codeshot code-2-accept-transaction internal/store/log.go 27
  codeshot code-3-race-test internal/store/ledger_test.go 147
else
  echo "(VS Code not available from here: take the three code screenshots by hand, see docs/PRESENTING.md)"
fi

# --- tidy up and report --------------------------------------------------------------------------
clear
rm -rf "$D" "$D-tampered"
bash scripts/gallery.sh >/dev/null 2>&1 && echo "README screenshot section updated."
echo "Captured $CAUGHT screenshot(s), $FAILED failed. They are in docs/screenshots/real/:"
ls -1 "$OUT" 2>/dev/null | sed 's/^/   /'
echo
echo "Look at each one now (check for anything private), then:"
echo "   git add docs README.md && git commit -m 'Add real screenshots' && git push"
