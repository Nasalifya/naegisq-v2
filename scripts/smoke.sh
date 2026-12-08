#!/usr/bin/env bash
# End-to-end check of the built program: init, users, payments, checkpoint,
# receipt, then tampering. Exits non-zero on any surprise.
set -eu
NQ=$(realpath "${1:-./naegisq}")
D=$(mktemp -d); trap 'rm -rf "$D"' EXIT
export NAEGISQ_PASSPHRASE="smoke test passphrase"
cd "$D"
"$NQ" init >/dev/null
"$NQ" user-add nasa >/dev/null; "$NQ" user-add lifya >/dev/null
for n in 1 2 3; do "$NQ" pay --from nasa --to lifya --note "pay $n" >/dev/null; done
"$NQ" checkpoint >/dev/null
# change the author passphrase, then use the new one
NAEGISQ_OLD_PASSPHRASE="$NAEGISQ_PASSPHRASE" NAEGISQ_NEW_PASSPHRASE="a different strong phrase" "$NQ" passwd >/dev/null
if "$NQ" checkpoint >/dev/null 2>&1; then echo "FAIL: old passphrase still works"; exit 1; fi
export NAEGISQ_PASSPHRASE="a different strong phrase"
"$NQ" pay --from nasa --to lifya --note "pay 4" >/dev/null 2>&1 && echo "FAIL: nasa key opened with the wrong passphrase" && exit 1
export NAEGISQ_PASSPHRASE="smoke test passphrase"
"$NQ" pay --from nasa --to lifya --note "pay 4" >/dev/null
export NAEGISQ_PASSPHRASE="a different strong phrase"
"$NQ" checkpoint >/dev/null
export NAEGISQ_PASSPHRASE="smoke test passphrase"
"$NQ" verify >/dev/null
ID=$("$NQ" list | sed -n 2p | sed 's/.*id=//')
"$NQ" receipt "$ID" --out r.json >/dev/null
"$NQ" check-receipt r.json >/dev/null
sed -i 's/pay 2/pay 9/' r.json
if "$NQ" check-receipt r.json >/dev/null 2>&1; then echo "FAIL: altered receipt accepted"; exit 1; fi
echo "smoke test passed"
