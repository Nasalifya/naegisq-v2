#!/usr/bin/env bash
# Checks that this computer is ready to run the NAegisQ demo and capture screenshots.
#   bash scripts/preflight.sh
export PATH=$PATH:/usr/local/go/bin
ok() { printf '  \033[32m[ok]\033[0m   %s\n' "$*"; }
no() { printf '  \033[31m[FIX]\033[0m  %s\n' "$*"; BAD=1; }
meh() { printf '  \033[33m[opt]\033[0m  %s\n' "$*"; }
BAD=0
echo "NAegisQ preflight"
command -v go >/dev/null && ok "Go: $(go version | cut -d' ' -f3)" || no "Go not found (run install-naegisq-wsl.sh)"
[ -x ./naegisq ] && ok "binary ./naegisq exists" || no "no ./naegisq: run  go build -o naegisq ./cmd/naegisq"
command -v python3 >/dev/null && ok "python3 (needed for the tamper step)" || no "python3 missing: sudo apt install python3"
for p in 8080 8081; do
  if (exec 3<>/dev/tcp/127.0.0.1/$p) 2>/dev/null; then no "port $p is busy: close the old server (Ctrl+C) or run  pkill -f 'naegisq serve'"; else ok "port $p is free"; fi
done
git diff --quiet 2>/dev/null && ok "git: no uncommitted changes" || meh "git has uncommitted changes (fine before a demo, commit afterwards)"
command -v gh >/dev/null && gh auth status >/dev/null 2>&1 && ok "GitHub login (gh) works" || meh "gh not logged in (only needed to push)"
if command -v powershell.exe >/dev/null; then ok "powershell.exe reachable (real window screenshots possible)"; else meh "powershell.exe not reachable: screenshots must be taken by hand (Win+Shift+S)"; fi
EDGE=""; for c in "/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" "/mnt/c/Program Files/Microsoft/Edge/Application/msedge.exe" "/mnt/c/Program Files/Google/Chrome/Application/chrome.exe"; do [ -x "$c" ] && EDGE=$c && break; done
[ -n "$EDGE" ] && ok "browser for app screenshots: $(basename "$EDGE")" || meh "no Edge or Chrome found under /mnt/c"
powershell.exe -NoProfile -Command "if (Get-Command ffmpeg.exe -ErrorAction SilentlyContinue) {exit 0} else {exit 1}" >/dev/null 2>&1 && ok "ffmpeg on Windows (video recording possible)" || meh "ffmpeg missing: for scripts/record.sh run in PowerShell  winget install Gyan.FFmpeg"
command -v code >/dev/null && ok "VS Code command (code) available" || meh "'code' not found: open VS Code once from WSL with  code .  to install its helper"
[ "$BAD" = 0 ] && echo "Ready." || { echo "Fix the [FIX] lines, then run this again."; exit 1; }
