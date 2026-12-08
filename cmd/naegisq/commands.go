// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/keystore"
	"github.com/nasalifya/naegisq/internal/ledger"
	"github.com/nasalifya/naegisq/internal/provenance"
	"github.com/nasalifya/naegisq/internal/store"
	"github.com/nasalifya/naegisq/internal/tx"
	"github.com/nasalifya/naegisq/internal/web"
	"golang.org/x/term"
)

// runStage2 handles the database commands. It returns false if cmd is not one.
func runStage2(cmd string, args []string) (handled bool, err error) {
	switch cmd {
	case "init", "user-add", "pay", "list", "verify", "checkpoint", "receipt", "check-receipt", "passwd", "serve", "deposit", "balances", "seed-demo":
	default:
		return false, nil
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	dir := fs.String("dir", "naegisq-data", "data folder")
	from := fs.String("from", "", "sender (pay)")
	to := fs.String("to", "", "recipient (pay)")
	note := fs.String("note", "", "payload text (pay)")
	out := fs.String("out", "", "output file (receipt)")
	amount := fs.String("amount", "", "amount in kwacha, e.g. 250 or 250.50 (pay, deposit)")
	ref := fs.String("ref", "", "reference shown to the recipient (pay, deposit)")
	addr := fs.String("addr", "127.0.0.1:8080", "listen address (serve); loopback only")
	// Accept flags before or after the positional argument.
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return true, err
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	switch cmd {
	case "init":
		return true, cmdInit(*dir)
	case "user-add":
		if len(pos) != 1 {
			return true, errors.New("usage: naegisq user-add [--dir D] <user-id>")
		}
		return true, cmdUserAdd(*dir, pos[0])
	case "pay":
		return true, cmdPay(*dir, *from, *to, *note, *amount, *ref)
	case "checkpoint":
		return true, cmdCheckpoint(*dir)
	case "deposit":
		return true, cmdDeposit(*dir, *to, *amount, *ref)
	case "balances":
		return true, cmdBalances(*dir)
	case "seed-demo":
		return true, cmdSeedDemo(*dir)
	case "serve":
		return true, cmdServe(*dir, *addr)
	case "passwd":
		id := "author"
		if len(pos) == 1 {
			id = pos[0]
		} else if len(pos) > 1 {
			return true, errors.New("usage: naegisq passwd [--dir D] [user-id]  (default: author)")
		}
		return true, cmdPasswd(*dir, id)
	case "receipt":
		if len(pos) != 1 {
			return true, errors.New("usage: naegisq receipt [--dir D] [--out FILE] <transaction-id>")
		}
		return true, cmdReceipt(*dir, pos[0], *out)
	case "check-receipt":
		if len(pos) != 1 {
			return true, errors.New("usage: naegisq check-receipt <receipt-file>")
		}
		return true, cmdCheckReceipt(pos[0])
	case "list":
		return true, cmdList(*dir)
	default:
		return true, cmdVerify(*dir)
	}
}

func dbPath(dir string) string      { return filepath.Join(dir, "naegisq.db") }
func keyPath(dir, id string) string { return filepath.Join(dir, "keys", id+".key") }
func validID(id string) bool {
	if id == "" || len(id) > 32 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// passphrase reads a passphrase. NAEGISQ_PASSPHRASE wins (for scripts and
// tests). Otherwise, on a terminal the typing is hidden; when input is piped,
// one line is read from standard input.
func passphrase(prompt string) ([]byte, error) {
	if p := os.Getenv("NAEGISQ_PASSPHRASE"); p != "" {
		return []byte(p), nil
	}
	return readSecret(prompt + ": ")
}

// newPassphrase asks twice on a terminal so a typo cannot lock you out.
func newPassphrase(prompt string) ([]byte, error) {
	if p := os.Getenv("NAEGISQ_PASSPHRASE"); p != "" {
		return []byte(p), nil
	}
	a, err := readSecret(fmt.Sprintf("%s (min %d characters): ", prompt, keystore.MinPassphrase))
	if err != nil {
		return nil, err
	}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, err := readSecret("Type it again to confirm: ")
		if err != nil {
			return nil, err
		}
		if string(a) != string(b) {
			return nil, errors.New("the two passphrases do not match")
		}
	}
	return a, nil
}

func readSecret(prompt string) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	fmt.Fprint(os.Stderr, prompt)
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return b, err
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return nil, errors.New("no passphrase given")
	}
	return []byte(strings.TrimRight(line, "\r\n")), nil
}

func cmdInit(dir string) error {
	if _, err := os.Stat(dbPath(dir)); err == nil {
		return fmt.Errorf("%s already exists; refusing to overwrite", dbPath(dir))
	}
	pass, err := newPassphrase("Choose a passphrase for the AUTHOR key")
	if err != nil {
		return err
	}
	author, err := identity.New("author")
	if err != nil {
		return err
	}
	if err := keystore.Save(keyPath(dir, "author"), author, pass); err != nil {
		return err
	}
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	a, err := s.InitAuthorship(author, time.Now())
	if err != nil {
		return err
	}
	fmt.Println(provenance.Banner())
	fmt.Println("Database:             ", dbPath(dir))
	fmt.Println("Author key (encrypted):", keyPath(dir, "author"))
	fmt.Println("Authorship fingerprint:", a.Fingerprint)
	fmt.Println()
	fmt.Println("NEXT: copy that fingerprint into your README and a public post. It is how anyone can")
	fmt.Println("check that a copy of this database was really created by you. BACK UP the author key")
	fmt.Println("file and remember the passphrase: if either is lost, you cannot prove authorship.")
	return nil
}

func cmdUserAdd(dir, id string) error {
	if !validID(id) {
		return errors.New("user id must be 1-32 characters: a-z, 0-9, - or _")
	}
	pass, err := newPassphrase("Choose a passphrase for " + id)
	if err != nil {
		return err
	}
	u, err := identity.New(id)
	if err != nil {
		return err
	}
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.AddUser(u.Public(), time.Now()); err != nil {
		return err
	}
	if err := keystore.Save(keyPath(dir, id), u, pass); err != nil {
		return err
	}
	fmt.Printf("Created %s. Fingerprint %s. Key saved to %s\n", id, u.Public().Fingerprint(), keyPath(dir, id))
	return nil
}

func cmdPay(dir, from, to, note, amount, ref string) error {
	if !validID(from) || to == "" {
		return errors.New(`usage: naegisq pay --from <id> --to <id> --amount 250.50 --ref "Groceries"`)
	}
	var payload string
	switch {
	case amount != "" && note != "":
		return errors.New("use either --amount/--ref (a payment) or --note (a plain text note), not both")
	case amount != "":
		minor, err := ledger.ParseAmount(amount)
		if err != nil {
			return err
		}
		if ref == "" {
			ref = "Payment"
		}
		if payload, err = ledger.Encode(ledger.Payment{Kind: ledger.KindPayment, AmountMinor: minor, Currency: ledger.Currency, Reference: ref}); err != nil {
			return err
		}
	case note != "":
		payload = note
	default:
		return errors.New(`usage: naegisq pay --from <id> --to <id> --amount 250.50 --ref "Groceries"`)
	}
	return submit(dir, from, to, payload, "Passphrase for "+from)
}

func cmdDeposit(dir, to, amount, ref string) error {
	if to == "" || amount == "" {
		return errors.New(`usage: naegisq deposit --to <id> --amount 1000 [--ref "Opening deposit"]  (signed by the treasury account, "bank")`)
	}
	minor, err := ledger.ParseAmount(amount)
	if err != nil {
		return err
	}
	if ref == "" {
		ref = "Deposit"
	}
	payload, err := ledger.Encode(ledger.Payment{Kind: ledger.KindDeposit, AmountMinor: minor, Currency: ledger.Currency, Reference: ref})
	if err != nil {
		return err
	}
	return submit(dir, ledger.Treasury, to, payload, "Passphrase for the treasury account ("+ledger.Treasury+")")
}

// submit signs a payload as the given user and stores it.
func submit(dir, from, to, payload, prompt string) error {
	pass, err := passphrase(prompt)
	if err != nil {
		return err
	}
	id, err := keystore.Load(keyPath(dir, from), pass)
	if err != nil {
		return err
	}
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	now := time.Now()
	t, err := tx.New(from, to, payload, now)
	if err != nil {
		return err
	}
	sg, err := tx.Sign(id, t)
	if err != nil {
		return err
	}
	if err := s.Accept(sg, now); err != nil {
		if errors.Is(err, ledger.ErrInsufficientFunds) {
			return fmt.Errorf("refused: %w", err)
		}
		return err
	}
	fmt.Println("Accepted and stored transaction", t.ID)
	return nil
}

func cmdBalances(dir string) error {
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	bal, problems, err := s.Balances()
	if err != nil {
		return err
	}
	ids, err := s.UserIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if id == "author" || id == ledger.Treasury {
			continue
		}
		fmt.Printf("%-12s %s %s\n", id, ledger.Currency, ledger.FormatMinor(bal[id]))
	}
	for _, p := range problems {
		fmt.Println("LEDGER PROBLEM:", p)
	}
	if len(problems) > 0 {
		return errors.New("the ledger has problems; run naegisq verify")
	}
	return nil
}

// cmdSeedDemo fills an empty database with made-up demo users and ten days of
// payments, so the dashboard and the demo video have something to show.
// Every demo user gets the SAME passphrase: this is demo data only.
func cmdSeedDemo(dir string) error {
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	if n, err := s.LogSize(); err != nil || n != 0 {
		return errors.New("seed-demo needs an empty log (run it right after init)")
	}
	pass, err := newPassphrase("One passphrase for ALL demo users (demo data only)")
	if err != nil {
		return err
	}
	now := time.Now()
	users := map[string]*identity.Identity{}
	for _, name := range []string{"bank", "nasa", "lifya", "mwila", "chanda"} {
		u, err := identity.New(name)
		if err != nil {
			return err
		}
		if err := s.AddUser(u.Public(), now); err != nil {
			return fmt.Errorf("%w (seed-demo needs a fresh data folder)", err)
		}
		if err := keystore.Save(keyPath(dir, name), u, pass); err != nil {
			return err
		}
		users[name] = u
	}
	day := 24 * time.Hour
	type ev struct {
		ago            time.Duration
		from, to, kind string
		amount, ref    string
	}
	events := []ev{
		{9 * day, "bank", "nasa", ledger.KindDeposit, "12500", "Opening deposit"},
		{9*day - time.Minute, "bank", "lifya", ledger.KindDeposit, "4200", "Opening deposit"},
		{9*day - 2*time.Minute, "bank", "mwila", ledger.KindDeposit, "1800", "Opening deposit"},
		{9*day - 3*time.Minute, "bank", "chanda", ledger.KindDeposit, "950", "Opening deposit"},
		{8 * day, "nasa", "lifya", ledger.KindPayment, "600", "Rent share"},
		{7 * day, "lifya", "nasa", ledger.KindPayment, "45", "Lunch"},
		{6 * day, "nasa", "mwila", ledger.KindPayment, "150", "Airtime and data"},
		{5 * day, "mwila", "chanda", ledger.KindPayment, "80", "Transport"},
		{4 * day, "nasa", "chanda", ledger.KindPayment, "320", "Textbooks"},
		{3 * day, "lifya", "mwila", ledger.KindPayment, "210", "Birthday gift"},
		{2 * day, "nasa", "lifya", ledger.KindPayment, "1250", "Groceries"},
		{day, "chanda", "nasa", ledger.KindPayment, "60", "Lunch refund"},
		{20 * time.Hour, "nasa", "mwila", ledger.KindPayment, "75.50", "Electricity tokens"},
		{6 * time.Hour, "lifya", "nasa", ledger.KindPayment, "300", "Fuel share"},
		{45 * time.Minute, "nasa", "lifya", ledger.KindPayment, "99.99", "Cinema tickets"},
	}
	for _, e := range events {
		minor, err := ledger.ParseAmount(e.amount)
		if err != nil {
			return err
		}
		payload, err := ledger.Encode(ledger.Payment{Kind: e.kind, AmountMinor: minor, Currency: ledger.Currency, Reference: e.ref})
		if err != nil {
			return err
		}
		at := now.Add(-e.ago)
		t, err := tx.New(e.from, e.to, payload, at)
		if err != nil {
			return err
		}
		sg, err := tx.Sign(users[e.from], t)
		if err != nil {
			return err
		}
		if err := s.Accept(sg, at); err != nil { // checked against its own timestamp, as if sent then
			return fmt.Errorf("%s -> %s %s: %w", e.from, e.to, e.amount, err)
		}
	}
	fmt.Printf("Created demo users bank, nasa, lifya, mwila, chanda and %d payments. Passphrase: the one you just chose.\n", len(events))
	fmt.Println("Next: naegisq checkpoint   then   naegisq serve")
	return nil
}

func cmdList(dir string) error {
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	all, err := s.List()
	if err != nil {
		return err
	}
	for i, sg := range all {
		fmt.Printf("%d  %s  %s -> %s  %q  id=%s\n", i, time.Unix(sg.Tx.Timestamp, 0).UTC().Format(time.RFC3339), sg.Tx.Sender, sg.Tx.Recipient, sg.Tx.Payload, sg.Tx.ID)
	}
	fmt.Printf("%d transaction(s)\n", len(all))
	return nil
}

func cmdVerify(dir string) error {
	if _, err := os.Stat(dbPath(dir)); err != nil {
		return err
	}
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	r, err := s.VerifyAll()
	if err != nil {
		return err
	}
	a := r.Authorship
	if a.Author != "" {
		if !r.AuthorshipOK {
			fmt.Println("WARNING: the details below are UNVERIFIED (the signature does not match)")
		}
		fmt.Printf("Author:      %s\nProject:     %s\nOrigin:      %s\nCreated:     %s\nFingerprint: %s\n",
			a.Author, a.Project, a.Origin, a.CreatedAt.Format(time.RFC3339), a.Fingerprint)
	}
	fmt.Printf("Log entries: %d   Transactions checked: %d   Checkpoints checked: %d\n", r.LogSize, r.Checked, r.Checkpoints)
	if len(r.Problems) > 0 {
		for _, p := range r.Problems {
			fmt.Println("PROBLEM:", p)
		}
		return errors.New("verification FAILED")
	}
	fmt.Println("OK: authorship record, transaction signatures, the log and every checkpoint are valid.")
	if r.Checkpoints == 0 && r.LogSize > 0 {
		fmt.Println("Note: no checkpoint yet, so deletion of recent records cannot be detected. Run `naegisq checkpoint`.")
	}
	return nil
}

func cmdCheckpoint(dir string) error {
	pass, err := passphrase("Passphrase for the AUTHOR key")
	if err != nil {
		return err
	}
	author, err := keystore.Load(keyPath(dir, "author"), pass)
	if err != nil {
		return err
	}
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	cp, err := s.CreateCheckpoint(author, time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("Checkpoint signed.\n  size: %d\n  root: %x\n  time: %s\n", cp.Size, cp.Root, time.Unix(cp.CreatedAt, 0).UTC().Format(time.RFC3339))
	fmt.Println("Publish the size and root somewhere you cannot silently edit (a GitHub release, a LinkedIn post).")
	fmt.Println("Anything removed or changed before this point can then be proven.")
	return nil
}

func cmdReceipt(dir, txID, out string) error {
	s, err := store.Open(dbPath(dir))
	if err != nil {
		return err
	}
	defer s.Close()
	rc, err := s.MakeReceipt(txID)
	if err != nil {
		return err
	}
	j, err := json.MarshalIndent(rc, "", "  ")
	if err != nil {
		return err
	}
	if out == "" {
		out = "receipt-" + txID[:8] + ".json"
	}
	if err := os.WriteFile(out, j, 0o644); err != nil {
		return err
	}
	fmt.Printf("Receipt written to %s (log entry %d of %d). Check it anywhere with: naegisq check-receipt %s\n", out, rc.Index, rc.TreeSize, out)
	return nil
}

func cmdCheckReceipt(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var rc store.Receipt
	if err := json.Unmarshal(data, &rc); err != nil {
		return errors.New("not a valid receipt file")
	}
	fp, err := store.VerifyReceipt(rc)
	if err != nil {
		return fmt.Errorf("RECEIPT INVALID: %w", err)
	}
	what := receiptSummary(rc.Tx.Tx.Payload)
	fmt.Printf("Receipt is valid.\n  transaction: %s -> %s  %s\n  log entry %d of %d, checkpoint signed %s\n",
		rc.Tx.Tx.Sender, rc.Tx.Tx.Recipient, what, rc.Index, rc.TreeSize, time.Unix(rc.CheckpointTime, 0).UTC().Format(time.RFC3339))
	fmt.Printf("  signed by author key fingerprint: %s\n", fp)
	fmt.Println("IMPORTANT: compare that fingerprint with the one the author published. A match proves who signed it.")
	return nil
}

// cmdPasswd changes the passphrase protecting a key file. The key itself, and
// so the fingerprint, does not change.
func cmdPasswd(dir, id string) error {
	if !validID(id) {
		return errors.New("invalid user id")
	}
	path := keyPath(dir, id)
	oldPass := []byte(os.Getenv("NAEGISQ_OLD_PASSPHRASE"))
	if len(oldPass) == 0 {
		var err error
		if oldPass, err = readSecret("Current passphrase for " + id + ": "); err != nil {
			return err
		}
	}
	key, err := keystore.Load(path, oldPass)
	if err != nil {
		return err
	}
	newPass := []byte(os.Getenv("NAEGISQ_NEW_PASSPHRASE"))
	if len(newPass) == 0 {
		if newPass, err = newPassphrase("New passphrase for " + id); err != nil {
			return err
		}
	}
	if string(newPass) == string(oldPass) {
		return errors.New("the new passphrase is the same as the old one")
	}
	if err := keystore.Save(path, key, newPass); err != nil {
		return err
	}
	// Prove it works before telling the user.
	if _, err := keystore.Load(path, newPass); err != nil {
		return fmt.Errorf("saved, but the new passphrase does not open the key: %w", err)
	}
	fmt.Printf("Passphrase changed for %s. Fingerprint is unchanged: %s\n", id, key.Public().Fingerprint())
	fmt.Println("Delete any old backup of this key file: it is still protected by the OLD passphrase.")
	return nil
}

// cmdServe starts the read-only dashboard. It refuses any address that is not
// loopback, so the page is never reachable from another machine.
func cmdServe(dir, addr string) error {
	if !web.IsLoopbackAddr(addr) {
		return errors.New("refusing to listen on " + addr + ": the dashboard is local only. Use 127.0.0.1:PORT")
	}
	if _, err := os.Stat(dbPath(dir)); err != nil {
		return err
	}
	srv := &http.Server{
		Addr: addr, Handler: web.Handler(dbPath(dir)),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	fmt.Println(provenance.Banner())
	fmt.Println("Dashboard: http://" + addr + "   (read-only, this computer only; press Ctrl+C to stop)")
	return srv.ListenAndServe()
}

// receiptSummary turns a payment payload into a readable line such as
// `ZMW 1,800.00 "Opening deposit"`. Anything it cannot read is shown as-is.
func receiptSummary(payload string) string {
	var p struct {
		Amount    int64  `json:"amount_minor"`
		Currency  string `json:"currency"`
		Reference string `json:"reference"`
	}
	if json.Unmarshal([]byte(payload), &p) != nil || p.Currency == "" {
		return payload
	}
	return fmt.Sprintf("%s %s %q", p.Currency, ledger.FormatMinor(p.Amount), p.Reference)
}
