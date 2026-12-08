// NAegisQ dashboard. All data is written with textContent, never as markup,
// so text stored in the database cannot become markup or script.
"use strict";

const $ = (id) => document.getElementById(id);

function el(tag, text, cls) {
  const e = document.createElement(tag);
  if (text !== undefined) e.textContent = text;
  if (cls) e.className = cls;
  return e;
}

async function getJSON(url) {
  const r = await fetch(url, { headers: { Accept: "application/json" } });
  if (!r.ok) throw new Error("The server answered " + r.status);
  return r.json();
}

function setBanner(kind, title, detail) {
  const b = $("banner");
  b.className = "banner " + kind;
  $("banner-title").textContent = title;
  $("banner-detail").textContent = detail;
}

function renderAuthor(a, verified) {
  $("byline").textContent = !verified ? "author details unverified" : (a.name ? "by " + a.name : "");
  const dl = $("author");
  dl.replaceChildren();
  if (!verified) {
    const w = el("p", "These details do NOT match their signature. Do not trust them.", "fp-result bad");
    dl.before(...(document.getElementById("author-warn") ? [] : [Object.assign(w, { id: "author-warn" })]));
  } else {
    const old = document.getElementById("author-warn");
    if (old) old.remove();
  }
  const rows = [
    ["Author", a.name],
    ["Project", a.project],
    ["Origin", a.origin],
    ["Created", a.created],
    ["Key fingerprint", a.fingerprint, "fp"],
  ];
  for (const [k, v, cls] of rows) {
    if (!v) continue;
    dl.append(el("dt", k), el("dd", v, cls));
  }
  compareFingerprint(a.fingerprint);
}

function compareFingerprint(actual) {
  const input = $("published").value.trim().toLowerCase().replace(/\s+/g, "");
  const out = $("fp-result");
  if (!input) { out.textContent = ""; out.className = "fp-result"; return; }
  if (input === (actual || "").toLowerCase()) {
    out.textContent = "Match. This database was signed by the author key you published.";
    out.className = "fp-result ok";
  } else {
    out.textContent = "No match. This is not the author key you published.";
    out.className = "fp-result bad";
  }
}

function renderCheckpoints(list, verified) {
  const box = $("checkpoints");
  box.replaceChildren();
  if (!list.length) {
    box.append(el("p", "None yet. Run naegisq checkpoint to sign the current log.", "muted"));
    return;
  }
  for (const c of [...list].reverse()) {
    const d = el("div", undefined, "cp");
    d.append(el("div", "Log of " + c.size + " transaction" + (c.size === 1 ? "" : "s") + ", signed " + c.time));
    d.append(el("div", c.root, "root"));
    box.append(d);
  }
  box.append(el("p", verified + " of " + list.length + " checked just now.", "muted small"));
}

async function renderTransactions() {
  const data = await getJSON("/api/transactions");
  const body = document.querySelector("#tx-table tbody");
  body.replaceChildren();
  $("tx-empty").hidden = data.transactions.length > 0;
  for (const t of [...data.transactions].reverse()) {
    const tr = document.createElement("tr");
    tr.append(el("td", String(t.index), "num"), el("td", t.time, "when"),
              el("td", t.sender), el("td", t.recipient), el("td", t.payload, "note"));
    const td = document.createElement("td");
    const a = el("a", "Receipt", "btn");
    a.href = "/api/receipt?id=" + encodeURIComponent(t.id);
    a.setAttribute("download", "");
    td.append(a);
    tr.append(td);
    body.append(tr);
  }
}

async function refresh() {
  setBanner("pending", "Checking the log…", "");
  try {
    const s = await getJSON("/api/status");
    renderAuthor(s.author, s.authorship_ok);
    renderCheckpoints(s.checkpoints, s.checkpoints_verified);
    const list = $("problems");
    list.replaceChildren();
    list.hidden = s.problems.length === 0;
    for (const p of s.problems) list.append(el("li", p));
    if (s.ok) {
      const cp = s.checkpoints.length
        ? "Every signature, the log, and " + s.checkpoints_verified + " signed checkpoint" + (s.checkpoints_verified === 1 ? "" : "s") + " check out."
        : "Signatures check out. No checkpoint has been signed yet, so deleted recent records could not be detected.";
      setBanner("ok", "Log verified", s.transactions_checked + " transaction" + (s.transactions_checked === 1 ? "" : "s") + " checked. " + cp);
    } else {
      setBanner("bad", "Tampering detected", "Something in this database does not match its signatures. Details below.");
    }
    await renderTransactions();
  } catch (e) {
    setBanner("bad", "Could not check the log", e.message);
  }
}

async function checkReceiptFile(file) {
  const out = $("receipt-result");
  out.replaceChildren();
  const box = el("div", undefined, "box");
  out.append(box);
  if (!file) return;
  if (file.size > 1 << 20) {
    box.classList.add("bad");
    box.append(el("p", "That file is too large to be a receipt."));
    return;
  }
  try {
    const r = await fetch("/api/check-receipt", { method: "POST", headers: { "Content-Type": "application/json" }, body: await file.text() });
    const j = await r.json();
    if (j.valid) {
      box.classList.add("ok");
      box.append(el("p", "Receipt is valid.", "mono"),
        el("p", j.sender + " to " + j.recipient + ": " + j.payload),
        el("p", "Log entry " + j.index + " of " + j.tree_size + ", checkpoint signed " + j.checkpoint_time + "."),
        el("p", "Signed by author key " + j.fingerprint + ". Compare it with the fingerprint the author published."));
    } else {
      box.classList.add("bad");
      box.append(el("p", "Receipt is NOT valid.", "mono"), el("p", j.error || "It could not be verified."));
    }
  } catch (e) {
    box.classList.add("bad");
    box.append(el("p", "Could not check that file: " + e.message));
  }
}

$("recheck").addEventListener("click", refresh);
$("published").addEventListener("input", async () => {
  try { compareFingerprint((await getJSON("/api/status")).author.fingerprint); } catch (_) {}
});
$("receipt-file").addEventListener("change", (ev) => checkReceiptFile(ev.target.files[0]));
refresh();
