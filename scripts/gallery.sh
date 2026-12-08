#!/usr/bin/env bash
# Rewrites the "real screenshots" block in README.md from whatever is in docs/screenshots/real/.
cd "$(dirname "$0")/.."
python3 - <<'PY'
import os, re
d = "docs/screenshots/real"
names = sorted(f for f in os.listdir(d) if f.lower().endswith(".png")) if os.path.isdir(d) else []
def group(prefix): return [n for n in names if n.startswith(prefix)]
cap = {
 "app-desktop-home": "Home (desktop)", "app-desktop-activity": "Activity", "app-desktop-security": "Security: log verified",
 "app-desktop-tampering-detected": "Tampering detected", "app-mobile-home": "Home (phone)", "app-mobile-activity": "Activity (phone)",
 "app-mobile-tampering": "Tampering detected (phone)", "terminal-1-tests": "All tests pass (-race)", "terminal-2-create": "Create the database",
 "terminal-3-balances": "Balances", "terminal-4-rules-refuse": "Overspending and paying the treasury are refused",
 "terminal-5-verify-ok": "verify: everything checks out", "terminal-6-tamper-caught": "verify: tampering caught",
 "terminal-7-attack-tests": "Every attack is a test", "code-1-ledger-rules": "The money rules", "code-2-accept-transaction": "Accepting a payment",
 "code-3-race-test": "Two payments racing to spend the same money",
 "code-4-crypto-suite-config": "Crypto settings: allowed algorithm bundles (NQ-1 active, NQ-0 rejected)",
 "code-5-keystore-settings": "Key vault settings: 600,000 PBKDF2 iterations",
 "code-6-ci-workflow": "CI: vet and race tests on Linux and Windows", "code-7-gitignore": ".gitignore: keys and databases are never committed",
 "code-8-go-mod": "Dependencies: go.mod"}
out = ["<!-- real-screenshots-start -->"]
if names:
    out.append("### Screenshots (taken on my own machine)\n")
    for title, pre in (("The app", "app-"), ("Terminal", "terminal-"), ("Code", "code-")):
        g = group(pre)
        if not g: continue
        out.append(f"**{title}**\n")
        for n in g:
            k = n[:-4]; out.append(f"![{cap.get(k,k)}]({d}/{n})  \n*{cap.get(k,k)}*\n")
out.append("<!-- real-screenshots-end -->")
block = "\n".join(out)
r = open("README.md").read()
if "<!-- real-screenshots-start -->" in r:
    r = re.sub(r"<!-- real-screenshots-start -->.*?<!-- real-screenshots-end -->", lambda m: block, r, flags=re.S)
else:
    r = r.replace("## Screenshots", block + "\n\n## Screenshots", 1)
open("README.md", "w").write(r)
print("gallery:", len(names), "images")
PY
