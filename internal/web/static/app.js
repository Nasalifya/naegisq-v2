// NAegisQ banking interface. Every piece of data is written with textContent
// or setAttribute, never as markup, so text stored in the database (a payment
// reference, a name) can never become script or HTML.
"use strict";

// ---------- tiny helpers ----------
function h(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (v == null || v === false) continue;
      if (k === "class") e.className = v;
      else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
      else e.setAttribute(k, v === true ? "" : String(v));
    }
  }
  for (const kid of kids.flat()) {
    if (kid == null || kid === false) continue;
    e.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
  }
  return e;
}

function show(view, ...kids) { view.replaceChildren(...kids.flat().filter((k) => k != null && k !== false)); }

const ICONS = {
  home: "M3 11l9-8 9 8v10a1 1 0 0 1-1 1h-5v-7H9v7H4a1 1 0 0 1-1-1z",
  list: "M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01",
  shield: "M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z",
  shieldcheck: "M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6zM9 12l2 2 4-4",
  send: "M22 2L11 13M22 2l-7 20-4-9-9-4z",
  download: "M12 3v12M7 10l5 5 5-5M5 21h14",
  search: "M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM21 21l-4.3-4.3",
  clock: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2",
  check: "M5 13l4 4L19 7",
  x: "M6 6l12 12M18 6L6 18",
  back: "M15 18l-6-6 6-6",
  key: "M15 7a4 4 0 1 1-3.5 6L4 20.5V17h3v-3h3l1.5-1.5A4 4 0 0 1 15 7z",
  link: "M10 14a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1M14 10a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1",
  lock: "M6 11h12v10H6zM8 11V8a4 4 0 0 1 8 0v3",
  coin: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9 10c0-1.5 1.5-2 3-2s3 .5 3 2-1.5 1.7-3 2-3 .5-3 2 1.5 2 3 2 3-.5 3-2",
};
function icon(name) {
  const ns = "http://www.w3.org/2000/svg";
  const s = document.createElementNS(ns, "svg");
  s.setAttribute("viewBox", "0 0 24 24");
  s.setAttribute("fill", "none");
  s.setAttribute("stroke", "currentColor");
  s.setAttribute("stroke-width", "2");
  s.setAttribute("stroke-linecap", "round");
  s.setAttribute("stroke-linejoin", "round");
  s.setAttribute("aria-hidden", "true");
  s.setAttribute("class", "i");
  const p = document.createElementNS(ns, "path");
  p.setAttribute("d", ICONS[name] || "");
  s.append(p);
  return s;
}
function shieldMark() {
  const s = icon("shield");
  s.removeAttribute("class");
  s.setAttribute("stroke-width", "1.6");
  return s;
}

const MINUS = "−";
const nf = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
function money(minor, cur) { return (cur || "ZMW") + " " + nf.format(minor / 100); }
function when(sec) {
  return new Date(sec * 1000).toLocaleString("en-GB", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
}
function clock(sec) { return new Date(sec * 1000).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" }); }
function dayLabel(sec) {
  const d = new Date(sec * 1000), t = new Date();
  const same = (a, b) => a.toDateString() === b.toDateString();
  const y = new Date(t); y.setDate(t.getDate() - 1);
  if (same(d, t)) return "Today";
  if (same(d, y)) return "Yesterday";
  return d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" });
}
function tone(id) { let n = 0; for (const c of id) n = (n * 31 + c.charCodeAt(0)) >>> 0; return "av" + (n % 6); }

function avatar(id, name, size) {
  if (id === "bank") return h("span", { class: "av treasury " + (size || "") }, icon("shield"));
  return h("span", { class: "av " + tone(id) + " " + (size || ""), "aria-hidden": "true" }, (name || id).charAt(0).toUpperCase());
}

async function getJSON(url) {
  const r = await fetch(url, { headers: { Accept: "application/json" } });
  if (!r.ok) throw new Error(r.status === 404 ? "Not found" : "The server answered " + r.status);
  return r.json();
}

// ---------- state ----------
const state = { user: null, accounts: [], status: null };
function savedUser() { try { return localStorage.getItem("naegisq.user"); } catch (_) { return null; } }
function saveUser(u) { try { localStorage.setItem("naegisq.user", u); } catch (_) { /* optional */ } }

// ---------- shell: nav, chip, brand ----------
const NAV = [["home", "Home", "#/home"], ["list", "Activity", "#/activity"], ["shield", "Security", "#/security"]];
function buildNav(current) {
  for (const id of ["nav", "tabbar"]) {
    const host = document.getElementById(id);
    host.replaceChildren();
    for (const [ic, label, href] of NAV) {
      const active = href === "#/" + current;
      host.append(h("a", { href, class: id === "nav" ? "" : "tab", "aria-current": active ? "page" : null }, icon(ic), label));
    }
  }
}
function setChip(el) {
  const s = state.status;
  el.className = "chip";
  if (!s) { el.className = "chip wait"; el.textContent = "Checking…"; return; }
  if (s.ok) el.textContent = "Log verified";
  else { el.className = "chip bad"; el.textContent = "Tampering detected"; }
}
function refreshChrome(current) {
  buildNav(current);
  setChip(document.getElementById("top-chip"));
  for (const id of ["brand-mark", "brand-mark-small"]) {
    const m = document.getElementById(id);
    if (!m.firstChild) m.append(shieldMark());
  }
}

// ---------- data ----------
async function loadBase() {
  const [acc, st] = await Promise.all([getJSON("/api/accounts"), getJSON("/api/status")]);
  state.accounts = acc.accounts.filter((a) => !a.treasury);
  state.all = acc.accounts;
  state.status = st;
  const names = state.accounts.map((a) => a.id);
  // ?as=name picks the account (handy for demos and screenshots); otherwise the last one used, else the author "nasa".
  const asParam = new URLSearchParams(location.search).get("as");
  if (names.includes(asParam)) state.user = asParam;
  if (!state.user || !names.includes(state.user)) {
    const saved = savedUser();
    state.user = names.includes(saved) ? saved : names.includes("nasa") ? "nasa" : names[0] || null;
  }
}
const acct = (id) => state.all.find((a) => a.id === id);

// ---------- pieces ----------
function amountCell(it) {
  if (it.kind === "note" || it.kind === "invalid") return h("span", { class: "note-amt" }, it.kind === "note" ? "Note" : "Invalid");
  const sign = it.direction === "in" ? "+" : MINUS;
  return h("span", { class: it.direction === "in" ? "in" : "" },
    h("span", { class: "sr" }, it.direction === "in" ? "Received " : "Sent "), sign + " " + money(it.amount_minor));
}
function statusCell(it) {
  return it.covered
    ? h("span", { class: "st ok" }, icon("shieldcheck"), "Sealed")
    : h("span", { class: "st" }, icon("clock"), "Pending");
}
function txRow(it) {
  const verb = it.kind === "deposit" ? "Deposit" : it.direction === "in" ? "From" : "To";
  const who = it.counterparty_name;
  const sub = it.reference || (it.kind === "deposit" ? "Deposit" : "");
  return h("a", { class: "row", href: "#/tx/" + encodeURIComponent(it.id), "aria-label": verb + " " + who },
    avatar(it.counterparty, it.counterparty_name),
    h("span", { class: "who" }, h("b", null, who), h("span", null, sub + " · " + clock(it.time))),
    h("span", { class: "amt" }, amountCell(it), h("br"), statusCell(it)));
}
function emptyState(user) {
  const cmd = 'naegisq pay --from ' + (user || "nasa") + ' --to lifya --amount 250 --ref "Groceries"';
  return h("div", { class: "empty" }, h("p", null, "No transactions yet."),
    h("p", { class: "small" }, "Payments are signed on the command line. Try:"), h("code", null, cmd));
}

// ---------- views ----------
function greeting() {
  const hr = new Date().getHours();
  return hr < 12 ? "Good morning" : hr < 18 ? "Good afternoon" : "Good evening";
}

function switcher(onPick) {
  if (state.accounts.length < 2) return null;
  return h("div", { class: "switch", role: "group", "aria-label": "Account" },
    state.accounts.map((a) => h("button", { type: "button", "aria-pressed": a.id === state.user ? "true" : "false",
      onclick: () => { state.user = a.id; saveUser(a.id); onPick(); } }, avatar(a.id, a.name, "sm"), a.name)));
}

async function viewHome(view) {
  const me = acct(state.user);
  if (!me) { show(view, emptyState(null)); return; }
  const act = await getJSON("/api/activity?user=" + encodeURIComponent(state.user));
  const s = state.status;
  const card = h("section", { class: "card-bal", "aria-label": "Account balance" },
    h("div", { class: "watermark" }, shieldMark()),
    h("div", { class: "row1" }, h("span", { class: "lbl" }, "Available balance"),
      h("span", { class: s.ok ? "chip" : "chip bad" }, s.ok ? "Verified" : "Tampering detected")),
    h("p", { class: "amount" }, money(act.balance_minor)),
    h("p", { class: "acct" }, "Key ID " + me.key_id),
    h("div", { class: "stats" },
      h("div", null, h("span", null, "Money in"), h("b", null, money(act.in_minor))),
      h("div", null, h("span", null, "Money out"), h("b", null, money(act.out_minor)))));

  const actions = h("div", { class: "actions" },
    h("button", { type: "button", class: "action", onclick: () => openSend(me) }, h("span", { class: "ic" }, icon("send")), "Send"),
    h("a", { class: "action", href: "#/activity" }, h("span", { class: "ic" }, icon("list")), "Activity"),
    h("a", { class: "action", href: "#/security" }, h("span", { class: "ic" }, icon("shieldcheck")), "Security"));

  const recent = act.items.slice(0, 5);
  show(view,
    h("div", { class: "greet" }, h("h1", null, greeting() + ", " + me.name)),
    switcher(() => render()),
    card, actions,
    h("div", { class: "sect-head" }, h("h2", null, "Recent activity"), act.items.length > 5 ? h("a", { href: "#/activity" }, "See all") : null),
    recent.length ? h("div", { class: "list" }, recent.map(txRow)) : h("div", { class: "list" }, emptyState(state.user)),
    h("p", { class: "footer-note" }, "Every transaction is signed with a quantum-safe signature and sealed in a tamper-evident log."));
}

async function viewActivity(view) {
  const me = acct(state.user);
  const act = await getJSON("/api/activity?user=" + encodeURIComponent(state.user));
  let filter = "all", query = "";
  const listHost = h("div");
  const draw = () => {
    const q = query.trim().toLowerCase();
    const items = act.items.filter((it) =>
      (filter === "all" || it.direction === filter) &&
      (!q || (it.counterparty_name + " " + it.reference).toLowerCase().includes(q)));
    listHost.replaceChildren();
    if (!items.length) { listHost.append(h("div", { class: "list" }, h("div", { class: "empty" }, act.items.length ? "Nothing matches." : emptyState(state.user)))); return; }
    let lastDay = null, group = null;
    for (const it of items) {
      const d = dayLabel(it.time);
      if (d !== lastDay) {
        listHost.append(h("h2", { class: "day" }, d));
        group = h("div", { class: "list" });
        listHost.append(group);
        lastDay = d;
      }
      group.append(txRow(it));
    }
  };
  const chips = h("div", { class: "chips", role: "group", "aria-label": "Filter" });
  const drawChips = () => {
    chips.replaceChildren(...[["all", "All"], ["in", "Money in"], ["out", "Money out"]].map(([k, label]) =>
      h("button", { type: "button", class: "fchip", "aria-pressed": filter === k ? "true" : "false",
        onclick: () => { filter = k; drawChips(); draw(); } }, label)));
  };
  drawChips();
  const input = h("input", { type: "search", placeholder: "Search name or reference", "aria-label": "Search transactions", autocomplete: "off" });
  input.addEventListener("input", () => { query = input.value; draw(); });
  show(view,
    h("h1", { class: "page-title" }, "Activity" + (me ? " · " + me.name : "")),
    switcher(() => render()),
    h("div", { class: "search" }, icon("search"), input), chips, listHost,
    act.truncated ? h("p", { class: "footer-note" }, "Showing the latest 500 transactions.") : null);
  draw();
}

function proofStep(kind, title, detail) {
  const ic = kind === "ok" ? "check" : kind === "bad" ? "x" : "clock";
  return h("li", null, h("span", { class: "dot " + (kind === "ok" ? "" : kind) }, icon(ic)), h("div", null, h("b", null, title), h("span", null, detail)));
}

async function viewTx(view, id) {
  const t = await getJSON("/api/tx?id=" + encodeURIComponent(id));
  const p = t.proof;
  const mineOut = t.sender === state.user, mineIn = t.recipient === state.user;
  let heading, other;
  if (t.kind === "deposit") { heading = "Deposit received"; other = t.sender; }
  else if (mineOut) { heading = "Sent to " + t.recipient_name; other = t.recipient; }
  else if (mineIn) { heading = "Received from " + t.sender_name; other = t.sender; }
  else { heading = t.sender_name + " to " + t.recipient_name; other = t.sender; }
  const money_ = t.kind === "note" || t.kind === "invalid" ? null : money(t.amount_minor, t.currency);
  const sign = mineOut ? MINUS + " " : mineIn || t.kind === "deposit" ? "+ " : "";

  const sealed = p.checkpoint_size > 0;
  const steps = h("ol", { class: "steps" },
    proofStep(p.signature_valid ? "ok" : "bad",
      p.signature_valid ? "Signed by " + t.sender_name : "Signature does NOT match",
      p.signature_valid ? (p.signature_algorithm || "ML-DSA-65") + " quantum-safe signature, " + p.signature_bytes.toLocaleString("en-GB") + " bytes. Nobody can change this payment without breaking it."
                        : "This record was changed after it was signed. Do not trust it."),
    proofStep("ok", "Recorded in the tamper-evident log", "Entry " + (p.log_index + 1) + " of " + p.log_size + ". Removing or reordering entries breaks the log."),
    sealed
      ? proofStep("ok", "Sealed by a signed checkpoint", "Checkpoint of " + p.checkpoint_size + " entries, signed " + when(Date.parse(p.checkpoint_time) / 1000) + ".")
      : proofStep("wait", "Waiting for the next checkpoint", "The author seals the log with naegisq checkpoint. Until then, deleting this entry could go unnoticed."));

  const tech = h("details", { class: "tech" }, h("summary", null, "Technical details"),
    h("dl", null,
      h("dt", null, "Suite"), h("dd", null, p.suite || "unknown"),
      h("dt", null, "Signature"), h("dd", null, p.signature_algorithm || "unknown"),
      h("dt", null, "Key exchange"), h("dd", null, p.key_exchange || "unknown"),
      h("dt", null, "Sender key"), h("dd", null, p.sender_fingerprint),
      h("dt", null, "Log leaf hash"), h("dd", null, p.leaf_hash),
      h("dt", null, "Transaction ID"), h("dd", null, t.id)));

  show(view,
    h("a", { class: "back", href: "#/activity" }, icon("back"), "Activity"),
    h("section", { class: "hero" }, avatar(other, other === "bank" ? "Treasury" : other, "lg"),
      h("p", { class: "what" }, heading),
      money_ ? h("p", { class: "big" }, sign + money_) : h("p", { class: "big note-amt" }, "Note"),
      h("span", { class: p.signature_valid ? "pill" : "pill bad" }, icon(p.signature_valid ? "shieldcheck" : "x"), p.signature_valid ? "Verified" : "Not verified")),
    h("dl", { class: "facts" },
      h("div", null, h("dt", null, "Date"), h("dd", null, when(t.time))),
      h("div", null, h("dt", null, "From"), h("dd", null, t.sender_name)),
      h("div", null, h("dt", null, "To"), h("dd", null, t.recipient_name)),
      h("div", null, h("dt", null, "Reference"), h("dd", null, t.reference))),
    h("section", { class: "proof", "aria-labelledby": "proof-h" },
      h("h2", { id: "proof-h" }, "Security proof"),
      h("p", { class: "muted small" }, "Checked just now, from the database itself."),
      steps,
      h("div", { class: "btn-row" },
        h("a", { class: "btn", href: "/api/receipt?id=" + encodeURIComponent(t.id), download: "" }, icon("download"), "Download receipt"),
        h("a", { class: "btn ghost", href: "#/security" }, "Check a receipt")),
      tech));
}

async function viewSecurity(view) {
  const s = state.status, a = s.author;
  const ok = s.ok;
  const banner = h("section", { class: ok ? "banner" : "banner bad", role: "status" },
    h("h2", null, ok ? "Log verified" : "Tampering detected"),
    h("p", null, ok
      ? s.transactions_checked + " transaction" + (s.transactions_checked === 1 ? "" : "s") + " checked. " +
        (s.checkpoints.length ? "Every signature, the log, and " + s.checkpoints_verified + " signed checkpoint" + (s.checkpoints_verified === 1 ? "" : "s") + " check out."
                              : "Signatures check out. No checkpoint has been signed yet, so deleted recent records could not be detected.")
      : "Something in this database does not match its signatures. Details below."),
    h("button", { type: "button", class: "btn ghost", onclick: async () => { await loadBase(); render(); } }, "Check again"));
  const problems = s.problems.length ? h("ul", { class: "problems" }, s.problems.map((p) => h("li", null, p))) : null;

  const explain = h("section", { class: "explain", "aria-label": "How your money is protected" },
    h("div", null, h("span", { class: "ic" }, icon("key")), h("div", null, h("b", null, "Quantum-safe signatures"),
      h("span", null, "Each payment is signed with ML-DSA-65, a NIST standard built to resist future quantum computers."))),
    h("div", null, h("span", { class: "ic" }, icon("link")), h("div", null, h("b", null, "Tamper-evident history"),
      h("span", null, "Payments are chained in a Merkle log, the same idea used by certificate transparency. Change or remove one and the proof breaks."))),
    h("div", null, h("span", { class: "ic" }, icon("lock")), h("div", null, h("b", null, "Keys stay off this page"),
      h("span", null, "This page only reads. Private keys live in encrypted files and signing happens on the command line."))));

  const fpOut = h("p", { class: "fp-result", role: "status" });
  const fpIn = h("input", { class: "input", type: "text", id: "published", autocomplete: "off", spellcheck: "false", placeholder: "paste it here to compare" });
  fpIn.addEventListener("input", () => {
    const v = fpIn.value.trim().toLowerCase().replace(/\s+/g, "");
    if (!v) { fpOut.className = "fp-result"; fpOut.textContent = ""; return; }
    const m = v === (a.fingerprint || "").toLowerCase();
    fpOut.className = "fp-result " + (m ? "ok" : "bad");
    fpOut.textContent = m ? "Match. This database was signed by the author key you published." : "No match. This is not the author key you published.";
  });
  const author = h("section", { class: "panel", "aria-labelledby": "auth-h" },
    h("h2", { id: "auth-h" }, "Who made this database"),
    s.authorship_ok ? null : h("p", { class: "fp-result bad" }, "These details do NOT match their signature. Do not trust them."),
    h("dl", { class: "kv" },
      h("dt", null, "Author"), h("dd", null, a.name || "unknown"),
      h("dt", null, "Origin"), h("dd", null, a.origin || ""),
      h("dt", null, "Created"), h("dd", null, a.created ? when(Date.parse(a.created) / 1000) : ""),
      h("dt", null, "Key fingerprint"), h("dd", { class: "fp" }, a.fingerprint || "")),
    h("label", { class: "field", for: "published" }, "Fingerprint published on GitHub"), fpIn, fpOut);

  const cps = h("section", { class: "panel", "aria-labelledby": "cp-h" }, h("h2", { id: "cp-h" }, "Signed checkpoints"),
    h("p", { class: "muted small" }, "Each is the author's signature over the log's size and root at that moment."),
    s.checkpoints.length
      ? [...s.checkpoints].reverse().map((c) => h("div", { class: "cp" }, h("div", null, "Log of " + c.size + " transaction" + (c.size === 1 ? "" : "s") + ", signed " + when(Date.parse(c.time) / 1000)), h("div", { class: "root" }, c.root)))
      : h("p", { class: "muted" }, "None yet. Run naegisq checkpoint to sign the current log."));

  const result = h("div", { class: "result", role: "status" });
  const file = h("input", { type: "file", accept: "application/json,.json", "aria-label": "Receipt file" });
  file.addEventListener("change", () => checkReceipt(file.files[0], result));
  const receipts = h("section", { class: "panel", "aria-labelledby": "rc-h" }, h("h2", { id: "rc-h" }, "Check a receipt"),
    h("p", { class: "muted small" }, "A receipt proves one transaction is in the signed log. This check needs no database and no secrets."), file, result);

  show(view, h("h1", { class: "page-title" }, "Security"), banner, problems, explain, author, cps, receipts,
    h("p", { class: "footer-note" }, "Research prototype. Not audited."));
}

async function checkReceipt(f, out) {
  out.replaceChildren();
  if (!f) return;
  const box = h("div", { class: "box" });
  out.append(box);
  if (f.size > 1 << 20) { box.classList.add("bad"); box.append(h("p", null, "That file is too large to be a receipt.")); return; }
  try {
    const r = await fetch("/api/check-receipt", { method: "POST", headers: { "Content-Type": "application/json" }, body: await f.text() });
    const j = await r.json();
    if (j.valid) {
      box.classList.add("ok");
      box.append(h("p", { class: "mono" }, "Receipt is valid."), h("p", null, j.sender + " to " + j.recipient + ": " + j.payload),
        h("p", null, "Log entry " + j.index + " of " + j.tree_size + ", checkpoint signed " + j.checkpoint_time + "."),
        h("p", null, "Signed by author key " + j.fingerprint + ". Compare it with the fingerprint the author published."));
    } else {
      box.classList.add("bad");
      box.append(h("p", { class: "mono" }, "Receipt is NOT valid."), h("p", null, j.error || "It could not be verified."));
    }
  } catch (e) {
    box.classList.add("bad");
    box.append(h("p", null, "Could not check that file: " + e.message));
  }
}

// ---------- send sheet (shows the command; this page never holds a key) ----------
function openSend(me) {
  const sheet = document.getElementById("sheet");
  const others = state.accounts.filter((a) => a.id !== me.id);
  const to = others.length ? others[0].id : "lifya";
  const cmd = 'naegisq pay \\\n  --from ' + me.id + ' \\\n  --to ' + to + ' \\\n  --amount 250.00 \\\n  --ref "Groceries"';
  const copy = h("button", { type: "button" }, "Copy");
  copy.addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(cmd); copy.textContent = "Copied"; } catch (_) { copy.textContent = "Select and copy"; }
  });
  sheet.replaceChildren(
    h("h2", { id: "sheet-title" }, "Send money"),
    h("p", null, "For safety, payments are signed on the command line, so this page never holds a key. Run this in your terminal and it will appear here."),
    h("div", { class: "cmd" }, h("code", null, cmd), copy),
    h("p", { class: "muted small" }, "Overspending is refused automatically: you can only send what your balance covers."),
    h("div", { class: "btn-row" }, h("button", { type: "button", class: "btn", onclick: () => sheet.close() }, "Done")));
  sheet.showModal();
}

// ---------- router ----------
async function render() {
  const view = document.getElementById("view");
  const route = (location.hash || "#/home").replace(/^#\//, "");
  const [name, arg] = route.split("/");
  const current = name === "tx" ? "activity" : ["home", "activity", "security"].includes(name) ? name : "home";
  try {
    if (!state.status || name === "home" || name === "security") await loadBase();
    refreshChrome(current);
    if (name === "tx" && arg) await viewTx(view, decodeURIComponent(arg));
    else if (name === "activity") await viewActivity(view);
    else if (name === "security") await viewSecurity(view);
    else await viewHome(view);
    document.title = "NAegisq · " + (current.charAt(0).toUpperCase() + current.slice(1));
  } catch (e) {
    show(view, h("div", { class: "banner bad", role: "alert" }, h("h2", null, "Something went wrong"), h("p", null, e.message),
      h("a", { class: "btn ghost", href: "#/home" }, "Back to home")));
  }
  view.focus({ preventScroll: true });
  window.scrollTo(0, 0);
}

window.addEventListener("hashchange", render);
refreshChrome("home");
render();
