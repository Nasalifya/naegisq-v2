#!/usr/bin/env bash
# The left-hand side of the demo video: types and runs each command at a calm pace, and flips the
# browser on the right at the right moments. Started by record.sh. By Nasalifya Simbeye.
set -u
NQ=$(realpath "${1:-./naegisq}"); ROOT=$(pwd)
export NAEGISQ_PASSPHRASE="demo only passphrase"
WTEMP=$(wslpath "$(cmd.exe /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")
PS=$(wslpath -w "$WTEMP/nq-record.ps1")
right() { powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PS" -Mode right -Url "$1" >/dev/null 2>&1; }
SPEED=${NQ_SPEED:-1}
wait_s() { sleep "$(awk "BEGIN{print $1*$SPEED}")"; }
title() { clear; printf '\033[1;32m%s\033[0m\n\n' "$*"; wait_s 2; }
run() {            # types a command like a person would, then runs it
  printf '\033[1;36m$\033[0m '
  local s="$*" i; for ((i=0;i<${#s};i++)); do printf '%s' "${s:$i:1}"; sleep 0.03; done; printf '\n'; wait_s 0.6
  eval "$*"; local rc=$?; printf '\n'; return $rc
}
nq() { "$NQ" "$@"; }
export -f nq 2>/dev/null; export NQ

clear
printf '\033[1;32mNAegisQ v2\033[0m  post-quantum banking security, by Nasalifya Simbeye\n\n'; wait_s 3

cd "$ROOT/demo-run"
title "1. Who built this, and the authorship proof"
run '"$NQ" about | head -5'; wait_s 3

title "2. A bank ledger with rules"
right "http://127.0.0.1:8080/?as=nasa#/home"; wait_s 3
run '"$NQ" balances'; wait_s 4

title "3. The rules refuse bad payments"
run '"$NQ" pay --from nasa --to lifya --amount 5000000 --ref "Too much" || true'; wait_s 3
run '"$NQ" pay --from nasa --to bank --amount 1 --ref "Nope" || true'; wait_s 3

title "4. Every payment is signed. Open one to see its proof."
right "http://127.0.0.1:8080/?as=nasa#/activity"; wait_s 6
right "http://127.0.0.1:8080/?as=nasa#/security"; wait_s 6

title "5. Verify the whole database"
run '"$NQ" verify'; wait_s 5

title "6. Now an attacker edits one amount inside a copy of the database"
cd "$ROOT/demo-run-tampered"
right "http://127.0.0.1:8081/?as=nasa#/security"; wait_s 3
run '"$NQ" verify || true'; wait_s 7

title "7. A receipt anyone can check offline"
cd "$ROOT/demo-run"
run '"$NQ" check-receipt receipt.json'; wait_s 4

title "Research prototype. Not audited. Code and docs: github.com/Nasalifya/naegisq-v2"
wait_s 4
