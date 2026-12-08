// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package ledger

import (
	"errors"
	"strings"
	"testing"

	"github.com/nasalifya/naegisq/internal/tx"
)

func pay(amount int64) Payment {
	return Payment{Kind: KindPayment, AmountMinor: amount, Currency: Currency, Reference: "Groceries"}
}
func dep(amount int64) Payment {
	return Payment{Kind: KindDeposit, AmountMinor: amount, Currency: Currency, Reference: "Opening deposit"}
}
func signed(id, from, to string, p Payment) tx.Signed {
	payload, _ := Encode(p)
	return tx.Signed{Tx: tx.Transaction{ID: id, Sender: from, Recipient: to, Payload: payload}}
}

func TestParseAmount(t *testing.T) {
	good := map[string]int64{"1": 100, "250": 25000, "250.5": 25050, "250.50": 25050, "0.01": 1, "1,234.56": 123456, " 7.00 ": 700, "9999999999.99": 999999999999}
	for in, want := range good {
		if got, err := ParseAmount(in); err != nil || got != want {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "0", "0.00", "-5", "+5", "1.234", "abc", "1e5", ".5", "5.", "1 000", "10000000000.01", "99999999999999", "NaN", "5.5.5"} {
		if _, err := ParseAmount(in); err == nil {
			t.Errorf("ParseAmount(%q) should fail", in)
		}
	}
}

func TestFormatMinor(t *testing.T) {
	for in, want := range map[int64]string{0: "0.00", 1: "0.01", 100: "1.00", 123456: "1,234.56", 100000000: "1,000,000.00", -250: "-2.50"} {
		if got := FormatMinor(in); got != want {
			t.Errorf("FormatMinor(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestEncodeParseRoundTrip(t *testing.T) {
	s, err := Encode(pay(25000))
	if err != nil {
		t.Fatal(err)
	}
	p, structured, err := Parse(s)
	if err != nil || !structured || p != pay(25000) {
		t.Fatalf("got %+v %v %v", p, structured, err)
	}
}

func TestPlainTextIsANoteNotAPayment(t *testing.T) {
	for _, s := range []string{"Transfer 5000 ZMW to account 002", "", "hello {not json}", "<b>x</b>"} {
		if _, structured, err := Parse(s); structured || err != nil {
			t.Errorf("%q should be a plain note", s)
		}
	}
}

func TestMalformedPaymentsAreRefusedNotTreatedAsNotes(t *testing.T) {
	bad := []string{
		`{"kind":"payment","amount_minor":-5,"currency":"ZMW","reference":"x"}`,
		`{"kind":"payment","amount_minor":0,"currency":"ZMW","reference":"x"}`,
		`{"kind":"payment","amount_minor":1000000000001,"currency":"ZMW","reference":"x"}`,
		`{"kind":"payment","amount_minor":100,"currency":"USD","reference":"x"}`,
		`{"kind":"mint","amount_minor":100,"currency":"ZMW","reference":"x"}`,
		`{"kind":"payment","amount_minor":100,"currency":"ZMW","reference":""}`,
		`{"kind":"payment","amount_minor":100,"currency":"ZMW","reference":"   "}`,
		`{"kind":"payment","amount_minor":100,"currency":"ZMW","reference":"a\u0000b"}`,
		`{"kind":"payment","amount_minor":100,"currency":"ZMW","reference":"` + strings.Repeat("x", 141) + `"}`,
		`{"kind":"payment","amount_minor":100.5,"currency":"ZMW","reference":"x"}`,
		`{"kind":"payment","amount_minor":100,"currency":"ZMW","reference":"x","extra":1}`,
		`{"kind":"payment","amount_minor":100,"currency":"ZMW","reference":"x"} {"more":1}`,
		`{"kind":"payment"`,
		`{}`,
	}
	for _, s := range bad {
		if _, structured, err := Parse(s); !structured || !errors.Is(err, ErrInvalidPayment) {
			t.Errorf("should be refused: %s (structured=%v err=%v)", s, structured, err)
		}
	}
}

func TestRules(t *testing.T) {
	b := Balances{}
	if err := b.Apply("nasa", "lifya", dep(100)); !errors.Is(err, ErrRule) {
		t.Fatalf("a user issued a deposit: %v", err)
	}
	if err := b.Apply(Treasury, "nasa", dep(100000)); err != nil {
		t.Fatal(err)
	}
	if err := b.Apply(Treasury, "nasa", pay(1)); !errors.Is(err, ErrRule) {
		t.Fatalf("treasury sent a payment: %v", err)
	}
	if err := b.Apply("nasa", Treasury, pay(1)); !errors.Is(err, ErrRule) {
		t.Fatalf("paid the treasury: %v", err)
	}
	if err := b.Apply("nasa", "nasa", pay(1)); !errors.Is(err, ErrRule) {
		t.Fatalf("paid self: %v", err)
	}
	if err := b.Apply("nasa", "lifya", pay(100001)); !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("overspend: %v", err)
	}
	if b["nasa"] != 100000 || b["lifya"] != 0 {
		t.Fatalf("a refused payment changed balances: %v", b)
	}
	if err := b.Apply("nasa", "lifya", pay(100000)); err != nil { // spend exactly everything
		t.Fatal(err)
	}
	if b["nasa"] != 0 || b["lifya"] != 100000 {
		t.Fatalf("balances wrong: %v", b)
	}
}

func TestMoneyIsConserved(t *testing.T) {
	b := Balances{}
	b.Apply(Treasury, "a", dep(50000))
	b.Apply(Treasury, "b", dep(30000))
	for i := 0; i < 50; i++ {
		b.Apply("a", "b", pay(int64(100+i)))
		b.Apply("b", "a", pay(int64(37+i)))
	}
	var sum int64
	for _, v := range b {
		sum += v
	}
	if sum != 80000 {
		t.Fatalf("money appeared or vanished: total %d, want 80000", sum)
	}
}

func TestReplayIsLenientAndReportsProblems(t *testing.T) {
	txs := []tx.Signed{
		signed("1", Treasury, "nasa", dep(10000)),
		{Tx: tx.Transaction{ID: "2", Sender: "nasa", Recipient: "lifya", Payload: "just a note"}},
		signed("3", "nasa", "lifya", pay(4000)),
		signed("4", "nasa", "lifya", pay(7000)), // overdraws
		{Tx: tx.Transaction{ID: "5", Sender: "nasa", Recipient: "lifya", Payload: `{"kind":"payment","amount_minor":-1}`}},
		signed("6", "lifya", "nasa", pay(1000)),
	}
	b, errs := Replay(txs)
	if len(errs) != 2 {
		t.Fatalf("expected 2 problems, got %d: %v", len(errs), errs)
	}
	if !errors.Is(errs[0], ErrInsufficientFunds) || !errors.Is(errs[1], ErrInvalidPayment) {
		t.Fatalf("wrong errors: %v", errs)
	}
	if b["nasa"] != 7000 || b["lifya"] != 3000 {
		t.Fatalf("balances: %v", b)
	}
}
