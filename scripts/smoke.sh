#!/usr/bin/env bash
# End-to-end check of the built program: init, users, payments, checkpoint,
# receipt, then tampering. Exits non-zero on any surprise.
set -eu
NQ=$(realpath "${1:-./naegisq}")
D=$(mktemp -d); trap 'rm -rf "$D"' EXIT
export NAEGISQ_PASSPHRASE="smoke test passphrase"
cd "$D"
"$NQ" init >/dev/null
"$NQ" user-add alice >/dev/null; "$NQ" user-add bob >/dev/null
for n in 1 2 3; do "$NQ" pay --from alice --to bob --note "pay $n" >/dev/null; done
"$NQ" checkpoint >/dev/null
"$NQ" verify >/dev/null
ID=$("$NQ" list | sed -n 2p | sed 's/.*id=//')
"$NQ" receipt "$ID" --out r.json >/dev/null
"$NQ" check-receipt r.json >/dev/null
sed -i 's/pay 2/pay 9/' r.json
if "$NQ" check-receipt r.json >/dev/null 2>&1; then echo "FAIL: altered receipt accepted"; exit 1; fi
echo "smoke test passed"
