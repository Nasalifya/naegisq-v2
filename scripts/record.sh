#!/usr/bin/env bash
# Records the whole demo as one MP4 with the terminal on the left and the banking app on the right.
# By Nasalifya Simbeye. Run from the project folder in WSL:   bash scripts/record.sh
# One time first (PowerShell):  winget install Gyan.FFmpeg
#   NQ_SPEED=1.5 bash scripts/record.sh   makes every pause 1.5x longer (for slower voice-over)
set -u
export PATH=$PATH:/usr/local/go/bin
cd "$(dirname "$0")/.."
command -v powershell.exe >/dev/null || { echo "powershell.exe not reachable from WSL"; exit 1; }
powershell.exe -NoProfile -Command "if (Get-Command ffmpeg.exe -ErrorAction SilentlyContinue) { exit 0 } else { exit 1 }" || {
  echo "ffmpeg is not installed on Windows. In PowerShell run:  winget install Gyan.FFmpeg"
  echo "Then close and reopen the terminal, and run this again."; exit 1; }
[ -x ./naegisq ] || go build -o naegisq ./cmd/naegisq || exit 1
pkill -f "naegisq serve" >/dev/null 2>&1

echo "Preparing the demo data (not recorded)..."
bash scripts/demo.sh ./naegisq >/dev/null 2>&1
[ -d demo-run-tampered ] || { echo "demo data failed: run  bash scripts/demo.sh ./naegisq  to see why"; exit 1; }
(cd demo-run && ../naegisq serve --addr 127.0.0.1:8080 >/dev/null 2>&1 &)
(cd demo-run-tampered && ../naegisq serve --addr 127.0.0.1:8081 >/dev/null 2>&1 &)
sleep 2

WTEMP=$(wslpath "$(cmd.exe /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")
cp scripts/record.ps1 "$WTEMP/nq-record.ps1"
PS=$(wslpath -w "$WTEMP/nq-record.ps1")
STAMP=$(date +%Y%m%d-%H%M%S)
WOUT=$(cmd.exe /c 'echo %USERPROFILE%' 2>/dev/null | tr -d '\r')"\\Videos\\naegisq-demo-$STAMP.mp4"
mkdir -p "$(wslpath "$(cmd.exe /c 'echo %USERPROFILE%' 2>/dev/null | tr -d '\r')")/Videos"

echo
echo "Recording will start in 5 seconds. Do not touch the mouse or keyboard until it says Done."
echo "Close notifications and anything private first. Press Ctrl+C now to cancel."
sleep 5

here=$(pwd)
if command -v wt.exe >/dev/null; then
  wt.exe -w new --suppressApplicationTitle wsl.exe -d "${WSL_DISTRO_NAME:-Ubuntu}" --cd "$here" bash -lc "sleep 1; bash scripts/showreel.sh ./naegisq; touch /tmp/nq-reel-done; sleep 1" >/dev/null 2>&1 &
else
  cmd.exe /c start "" wsl.exe -d "${WSL_DISTRO_NAME:-Ubuntu}" --cd "$here" bash -lc "bash scripts/showreel.sh ./naegisq; touch /tmp/nq-reel-done" >/dev/null 2>&1 &
fi
rm -f /tmp/nq-reel-done
sleep 2
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PS" -Mode left >/dev/null 2>&1
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PS" -Mode start -Out "$WOUT" | tr -d '\r'
for _ in $(seq 1 400); do [ -f /tmp/nq-reel-done ] && break; sleep 1; done
sleep 2
FINAL=$(powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PS" -Mode stop | tr -d '\r' | tail -1)
powershell.exe -NoProfile -Command "Get-CimInstance Win32_Process | Where-Object { \$_.CommandLine -like '*nq-rec-profile*' } | ForEach-Object { Stop-Process -Id \$_.ProcessId -Force }" >/dev/null 2>&1
pkill -f "naegisq serve" >/dev/null 2>&1
echo "Done. Video: $FINAL"
echo "In Windows Explorer it is in your Videos folder. Trim the start and end in Clipchamp or Photos."
