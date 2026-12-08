#!/usr/bin/env bash
# One-command demo of NAegisQ, by Nasalifya Simbeye. Safe to run any time: it uses its own
# throwaway folder and never touches your real naegisq-data.
#   bash scripts/demo.sh [path-to-naegisq-binary] [work-folder]
# Then open the dashboards it prints. Good for screen recordings.
set -u
NQ=$(realpath "${1:-./naegisq}")
W=${2:-demo-run}
export NAEGISQ_PASSPHRASE="demo only passphrase"
# NQ_PAUSE=1 waits for Enter after each section, so you can screenshot each screen cleanly.
say() {
  if [ "${NQ_PAUSE:-0}" = 1 ] && [ -n "${STARTED:-}" ]; then printf '\n\033[2m[press Enter for the next step]\033[0m'; read -r _ </dev/tty; clear; fi
  STARTED=1; printf '\n\033[1;32m== %s\033[0m\n' "$*"
}
rm -rf "$W" "$W-tampered"; mkdir -p "$W"; cd "$W"

say "1. Who built this"
"$NQ" about | head -5

say "2. Create a fresh database signed with the author's quantum-safe key"
"$NQ" init | sed -n 1,4p

say "3. Create the treasury and four customers, plus 15 signed payments over 9 days"
"$NQ" seed-demo

say "4. Balances (money is conserved: only the treasury can create it)"
"$NQ" balances

say "5. Rules in action: overspending and paying the treasury are refused"
"$NQ" pay --from nasa --to lifya --amount 5000000 --ref "Too much" || true
"$NQ" pay --from nasa --to bank --amount 1 --ref "Nope" || true

say "6. Seal the log with a signed checkpoint, then add one more payment"
"$NQ" checkpoint
"$NQ" pay --from nasa --to lifya --amount 75.00 --ref "Airtime"

say "7. Verify everything: signatures, log, checkpoint, ledger"
"$NQ" verify

say "8. Portable receipt that anyone can check offline"
ID=$("$NQ" list | sed -n '3s/.*id=//p')
if [ -n "${ID:-}" ] && "$NQ" receipt "$ID" --out receipt.json >/dev/null 2>&1; then
  "$NQ" check-receipt receipt.json
else
  echo "(receipt step skipped: could not read a transaction id)"
fi

say "9. Tamper test: change one amount inside a copy of the database"
cd ..
cp -r "$W" "$W-tampered"
if command -v python3 >/dev/null 2>&1; then
  python3 - "$W-tampered/naegisq-data/naegisq.db" <<'PY'
import sqlite3, sys
c = sqlite3.connect(sys.argv[1])
row = c.execute("select id, payload from transactions where payload like '%amount_minor%' order by ts limit 1 offset 2").fetchone()
new = row[1].replace('"amount_minor":', '"amount_minor":9')
c.execute("update transactions set payload=? where id=?", (new, row[0])); c.commit()
print("Edited one payment's amount directly in the database file.")
PY
  cd "$W-tampered"; "$NQ" verify; echo "(verify exit code: $? - non-zero means tampering was caught)"; cd ..
else
  echo "(python3 not found: tamper step skipped)"
fi

say "Done. See it in a browser:"
echo "  healthy:  cd $W && $NQ serve --addr 127.0.0.1:8080"
echo "  tampered: cd $W-tampered && $NQ serve --addr 127.0.0.1:8081"
echo "  passphrase for both: demo only passphrase"
