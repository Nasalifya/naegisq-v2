// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package store

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/ledger"
	"github.com/nasalifya/naegisq/internal/tx"
)

type bank struct {
	s                 *Store
	path              string
	bank, nasa, lifya *identity.Identity
}

func newBank(t *testing.T) bank {
	t.Helper()
	s, path, _ := newStore(t)
	b := bank{s: s, path: path}
	for _, p := range []struct {
		id  string
		dst **identity.Identity
	}{{"bank", &b.bank}, {"nasa", &b.nasa}, {"lifya", &b.lifya}} {
		id, _ := identity.New(p.id)
		if err := s.AddUser(id.Public(), now); err != nil {
			t.Fatal(err)
		}
		*p.dst = id
	}
	return b
}

func (b bank) send(from *identity.Identity, to string, p ledger.Payment) error {
	payload, err := ledger.Encode(p)
	if err != nil {
		return err
	}
	return b.sendRaw(from, to, payload)
}

func (b bank) sendRaw(from *identity.Identity, to, payload string) error {
	trx, _ := tx.New(from.ID, to, payload, now)
	sg, err := tx.Sign(from, trx)
	if err != nil {
		return err
	}
	return b.s.Accept(sg, now)
}

func pay(amount int64) ledger.Payment {
	return ledger.Payment{Kind: ledger.KindPayment, AmountMinor: amount, Currency: ledger.Currency, Reference: "Groceries"}
}
func dep(amount int64) ledger.Payment {
	return ledger.Payment{Kind: ledger.KindDeposit, AmountMinor: amount, Currency: ledger.Currency, Reference: "Opening deposit"}
}

func TestDepositsAndPaymentsMoveBalances(t *testing.T) {
	b := newBank(t)
	if err := b.send(b.bank, "nasa", dep(100000)); err != nil {
		t.Fatal(err)
	}
	if err := b.send(b.nasa, "lifya", pay(25050)); err != nil {
		t.Fatal(err)
	}
	bal, problems, err := b.s.Balances()
	if err != nil || len(problems) != 0 {
		t.Fatalf("%v %v", err, problems)
	}
	if bal["nasa"] != 74950 || bal["lifya"] != 25050 {
		t.Fatalf("balances: %v", bal)
	}
}

func TestOverspendingIsRefusedAndStoresNothing(t *testing.T) {
	b := newBank(t)
	b.send(b.bank, "nasa", dep(10000))
	before, _ := b.s.LogSize()
	if err := b.send(b.nasa, "lifya", pay(10001)); !errors.Is(err, ledger.ErrInsufficientFunds) {
		t.Fatalf("expected insufficient funds, got %v", err)
	}
	if after, _ := b.s.LogSize(); after != before {
		t.Fatalf("a refused payment was logged (%d -> %d)", before, after)
	}
	if err := b.send(b.nasa, "lifya", pay(10000)); err != nil { // exactly the balance is fine
		t.Fatal(err)
	}
}

func TestNobodyButTheTreasuryCanCreateMoney(t *testing.T) {
	b := newBank(t)
	if err := b.send(b.nasa, "lifya", dep(500000)); !errors.Is(err, ledger.ErrRule) {
		t.Fatalf("a user issued a deposit: %v", err)
	}
	if bal, _, _ := b.s.Balances(); len(bal) != 0 && (bal["nasa"] != 0 || bal["lifya"] != 0) {
		t.Fatalf("money appeared: %v", bal)
	}
}

func TestBadRecipientsAndSelfPaymentsAreRefused(t *testing.T) {
	b := newBank(t)
	b.send(b.bank, "nasa", dep(10000))
	if err := b.send(b.nasa, "ghost", pay(100)); err == nil {
		t.Fatal("payment to an unregistered user accepted")
	}
	if err := b.send(b.nasa, "nasa", pay(100)); !errors.Is(err, ledger.ErrRule) {
		t.Fatalf("self payment: %v", err)
	}
	if err := b.send(b.nasa, "bank", pay(100)); !errors.Is(err, ledger.ErrRule) {
		t.Fatalf("payment to treasury: %v", err)
	}
}

func TestMalformedPaymentJSONIsRefusedNotStoredAsANote(t *testing.T) {
	b := newBank(t)
	b.send(b.bank, "nasa", dep(10000))
	for _, payload := range []string{
		`{"kind":"payment","amount_minor":-100,"currency":"ZMW","reference":"x"}`,
		`{"kind":"payment","amount_minor":100,"currency":"USD","reference":"x"}`,
		`{"kind":"payment"`,
	} {
		if err := b.sendRaw(b.nasa, "lifya", payload); !errors.Is(err, ledger.ErrInvalidPayment) {
			t.Errorf("%s: got %v", payload, err)
		}
	}
	if n, _ := b.s.LogSize(); n != 1 {
		t.Fatalf("malformed payments were logged: size %d", n)
	}
}

func TestPlainNotesStillWorkAndMoveNoMoney(t *testing.T) {
	b := newBank(t)
	if err := b.sendRaw(b.nasa, "lifya", "Transfer 5000 ZMW to account 002"); err != nil {
		t.Fatal(err)
	}
	if bal, _, _ := b.s.Balances(); bal["nasa"] != 0 || bal["lifya"] != 0 {
		t.Fatalf("a note moved money: %v", bal)
	}
}

// Two separate connections race to spend the same money. Exactly one may win.
func TestRacingPaymentsCannotOverspend(t *testing.T) {
	b := newBank(t)
	b.send(b.bank, "nasa", dep(100000))
	s2, err := Open(b.path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	stores := []*Store{b.s, s2}
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			payload, _ := ledger.Encode(pay(60000))
			trx, _ := tx.New("nasa", "lifya", payload, now)
			sg, _ := tx.Sign(b.nasa, trx)
			results[i] = stores[i%2].Accept(sg, now)
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		if err == nil {
			ok++
		}
	}
	bal, problems, _ := b.s.Balances()
	if ok != 1 || bal["nasa"] != 40000 || bal["lifya"] != 60000 || len(problems) != 0 {
		t.Fatalf("race: %d succeeded, balances %v, problems %v, results %v", ok, bal, problems, results)
	}
}

func TestVerifyFlagsALedgerViolationInsertedBehindTheScenes(t *testing.T) {
	// Properly signed overdrawing payment, written straight into the tables.
	b := newBank(t)
	b.send(b.bank, "nasa", dep(10000))
	payload, _ := ledger.Encode(pay(999999))
	trx, _ := tx.New("nasa", "lifya", payload, now)
	sg, _ := tx.Sign(b.nasa, trx)
	leaf, _ := sg.LeafHash()
	b.s.Close()
	raw(t, b.path,
		fmt.Sprintf(`INSERT INTO transactions(id,sender,recipient,ts,nonce,suite,payload,signature,accepted_at) VALUES('%s','nasa','lifya',%d,'%s','%s','%s',x'%x',1)`,
			sg.Tx.ID, sg.Tx.Timestamp, sg.Tx.Nonce, sg.Tx.Suite, payload, sg.Signature),
		fmt.Sprintf(`INSERT INTO log_leaves(idx,tx_id,leaf_hash) VALUES(1,'%s',x'%x')`, sg.Tx.ID, leaf[:]))
	r := problems(t, b.path)
	if !has(r, "ledger:") || !has(r, "insufficient funds") {
		t.Fatalf("overdraft not flagged: %v", r.Problems)
	}
}

func TestAcceptRefusesOnAnAlreadyInconsistentLedger(t *testing.T) {
	b := newBank(t)
	b.send(b.bank, "nasa", dep(10000))
	b.send(b.nasa, "lifya", pay(9000))
	b.s.Close()
	// Corrupt history by making the deposit smaller, then try to continue.
	payload, _ := ledger.Encode(dep(100))
	raw(t, b.path, fmt.Sprintf(`UPDATE transactions SET payload='%s' WHERE sender='bank'`, payload))
	s2, _ := Open(b.path)
	defer s2.Close()
	b2 := bank{s: s2, path: b.path, bank: b.bank, nasa: b.nasa, lifya: b.lifya}
	if err := b2.send(b.lifya, "nasa", pay(100)); err == nil {
		t.Fatal("a payment was accepted on top of an inconsistent ledger")
	}
}
