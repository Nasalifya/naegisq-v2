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
"$NQ" user-add bank >/dev/null
"$NQ" deposit --to nasa --amount 500.00 --ref "Opening deposit" >/dev/null
"$NQ" pay --from nasa --to lifya --amount 120.50 --ref "Lunch" >/dev/null
[ "$("$NQ" balances | grep -c '379.50')" -ge 1 ] || { echo "FAIL: balance after payment"; exit 1; }
if "$NQ" pay --from nasa --to lifya --amount 99999 --ref "Too much" >/dev/null 2>&1; then echo "FAIL: overspend accepted"; exit 1; fi
if "$NQ" pay --from nasa --to bank --amount 1 --ref "x" >/dev/null 2>&1; then echo "FAIL: payment to treasury accepted"; exit 1; fi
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
# dashboard: reachable on loopback, refuses a foreign Host header
"$NQ" serve --addr 127.0.0.1:18099 >/dev/null 2>&1 &
SP=$!; trap 'kill $SP 2>/dev/null; rm -rf "$D"' EXIT; sleep 1
[ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18099/api/status)" = 200 ] || { echo "FAIL: dashboard"; exit 1; }
[ "$(curl -s -o /dev/null -w '%{http_code}' -H 'Host: evil.example' http://127.0.0.1:18099/api/status)" = 403 ] || { echo "FAIL: host check"; exit 1; }
for u in accounts "activity?user=nasa"; do
  [ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:18099/api/$u")" = 200 ] || { echo "FAIL: api $u"; exit 1; }
done
[ "$(curl -s -o /dev/null -w '%{http_code}' 'http://127.0.0.1:18099/api/activity?user=nobody')" = 404 ] || { echo "FAIL: unknown user"; exit 1; }
echo "smoke test passed"
