#!/usr/bin/env bash
# Takes REAL screenshots of your code and configuration files in VS Code.
#   bash scripts/capture-code.sh
# Opens each file at a useful line in VS Code, waits for it to show, and screenshots the VS Code window.
# Maximise nothing yourself: just leave VS Code in front and do not click for about a minute.
set -u
cd "$(dirname "$0")/.."
ROOT=$PWD; OUT=$ROOT/docs/screenshots/real; mkdir -p "$OUT"
command -v powershell.exe >/dev/null || { echo "powershell.exe is not reachable from WSL, so use Win+Shift+S by hand."; exit 1; }
WTEMP=$(wslpath "$(cmd.exe /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")
cp scripts/shot.ps1 "$WTEMP/nq-shot.ps1"

# Find VS Code: the 'code' command from WSL, else Code.exe on Windows.
OPEN=""
if command -v code >/dev/null 2>&1; then
  OPEN="wsl-code"
else
  for c in /mnt/c/Users/*/AppData/Local/Programs/Microsoft\ VS\ Code/Code.exe "/mnt/c/Program Files/Microsoft VS Code/Code.exe"; do
    [ -x "$c" ] && { WINCODE=$c; OPEN="win-code"; break; }
  done
fi
[ -z "$OPEN" ] && { echo "VS Code was not found. Install it from https://code.visualstudio.com, then run this again."; exit 1; }
echo "Using VS Code ($OPEN)."

open_at() { # open_at <relative file> <line>
  if [ "$OPEN" = wsl-code ]; then
    code -r -g "$ROOT/$1:$2" "$ROOT/$1" >/dev/null 2>&1
  else
    local distro=${WSL_DISTRO_NAME:-Ubuntu}
    local win; win=$(wslpath -w "$ROOT/$1")
    "$WINCODE" -r -g "$win:$2" >/dev/null 2>&1
  fi
}
shot() {
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(wslpath -w "$WTEMP/nq-shot.ps1")" -Out "$(wslpath -w "$OUT/$1.png")" >/dev/null 2>"$WTEMP/nq-shot.err"
  if [ -s "$OUT/$1.png" ]; then echo "   saved $1"; else echo "   could not capture $1: $(head -c 200 "$WTEMP/nq-shot.err")"; fi
}
cap() { open_at "$2" "$3"; sleep 7; shot "$1"; }

echo "Opening files. Do not click anything until it says Done."
cap code-1-ledger-rules          internal/ledger/ledger.go        170
cap code-2-accept-transaction    internal/store/log.go            27
cap code-3-race-test             internal/store/ledger_test.go    147
cap code-4-crypto-suite-config   internal/suite/suite.go          40
cap code-5-keystore-settings     internal/keystore/keystore.go    26
cap code-6-ci-workflow           .github/workflows/ci.yml         1
cap code-7-gitignore             .gitignore                       1
cap code-8-go-mod                go.mod                           1
bash scripts/gallery.sh >/dev/null 2>&1 && echo "README screenshot section updated."
echo "Done. Check the images in docs/screenshots/real/ for anything private, then commit."
