// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package ledger gives transactions their banking meaning: amounts, balances
// and the rules that stop overspending.
//
// A transaction's payload is either plain text (a legacy note, which moves no
// money) or a JSON payment such as
//
//	{"kind":"payment","amount_minor":25000,"currency":"ZMW","reference":"Groceries"}
//
// Amounts are whole ngwee (1/100 of a kwacha) in an integer, never a float, so
// there is no rounding error. The payload is part of what the sender signs, so
// the amount cannot be changed without breaking the signature.
//
// Rules, enforced when a transaction is accepted AND re-checked by `verify`:
//   - Only the treasury account ("bank") can issue deposits; nobody else can create money.
//   - The treasury cannot send payments, and nobody can pay it or themselves.
//   - A payment larger than the sender's balance is refused.
//   - A payload that looks like JSON but is not a valid payment is refused,
//     so a malformed payment can never be mistaken for a harmless note.
package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nasalifya/naegisq/internal/tx"
)

// Ledger constants.
const (
	Currency          = "ZMW"
	Treasury          = "bank"
	KindPayment       = "payment"
	KindDeposit       = "deposit"
	MaxAmountMinor    = int64(1_000_000_000_000) // 10 billion kwacha
	MaxReferenceRunes = 140
)

// Errors. Use errors.Is.
var (
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrRule              = errors.New("ledger rule violated")
	ErrInvalidPayment    = errors.New("invalid payment")
)

// Payment is the structured payload of a money-moving transaction.
type Payment struct {
	Kind        string `json:"kind"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
	Reference   string `json:"reference"`
}

// Validate checks a payment's own fields (not balances).
func (p Payment) Validate() error {
	if p.Kind != KindPayment && p.Kind != KindDeposit {
		return fmt.Errorf("%w: unknown kind %q", ErrInvalidPayment, p.Kind)
	}
	if p.AmountMinor < 1 || p.AmountMinor > MaxAmountMinor {
		return fmt.Errorf("%w: amount must be between 0.01 and %s", ErrInvalidPayment, FormatMinor(MaxAmountMinor))
	}
	if p.Currency != Currency {
		return fmt.Errorf("%w: only %s is supported", ErrInvalidPayment, Currency)
	}
	ref := p.Reference
	if !utf8.ValidString(ref) || strings.TrimSpace(ref) == "" || utf8.RuneCountInString(ref) > MaxReferenceRunes {
		return fmt.Errorf("%w: reference must be 1 to %d characters", ErrInvalidPayment, MaxReferenceRunes)
	}
	for _, r := range ref {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: reference contains control characters", ErrInvalidPayment)
		}
	}
	return nil
}

// Encode validates a payment and returns the payload string to sign.
func Encode(p Payment) (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	b, err := json.Marshal(p)
	return string(b), err
}

// Parse classifies a payload. structured is false for plain-text notes. It is
// true for anything that looks like JSON, and then err says whether it is a
// valid payment.
func Parse(payload string) (p Payment, structured bool, err error) {
	if !strings.HasPrefix(strings.TrimSpace(payload), "{") {
		return Payment{}, false, nil
	}
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Payment{}, true, fmt.Errorf("%w: not a valid payment document", ErrInvalidPayment)
	}
	if dec.More() {
		return Payment{}, true, fmt.Errorf("%w: unexpected data after the payment", ErrInvalidPayment)
	}
	if err := p.Validate(); err != nil {
		return Payment{}, true, err
	}
	return p, true, nil
}

// ParseAmount turns "1234.5" or "1,234.50" into ngwee. At most two decimals.
func ParseAmount(s string) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") || strings.HasSuffix(s, ".") {
		return 0, errors.New("amount must be a positive number like 250 or 250.50")
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 || !digits(whole) || (frac != "" && !digits(frac)) || len(whole) > 12 {
		return 0, errors.New("amount must be a positive number like 250 or 250.50 (at most 2 decimals)")
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	m := w*100 + f
	if m < 1 || m > MaxAmountMinor {
		return 0, fmt.Errorf("amount must be between 0.01 and %s", FormatMinor(MaxAmountMinor))
	}
	return m, nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// FormatMinor formats ngwee as "1,234.56".
func FormatMinor(m int64) string {
	neg := m < 0
	if neg {
		m = -m
	}
	whole := strconv.FormatInt(m/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := fmt.Sprintf("%s.%02d", b.String(), m%100)
	if neg {
		out = "-" + out
	}
	return out
}

// Balances maps user ID to balance in ngwee.
type Balances map[string]int64

// Apply enforces the ledger rules and, if they hold, moves the money.
func (b Balances) Apply(sender, recipient string, p Payment) error {
	if sender == recipient {
		return fmt.Errorf("%w: you cannot send money to yourself", ErrRule)
	}
	if recipient == Treasury {
		return fmt.Errorf("%w: nobody can pay the treasury account", ErrRule)
	}
	switch p.Kind {
	case KindDeposit:
		if sender != Treasury {
			return fmt.Errorf("%w: only the treasury account can issue deposits", ErrRule)
		}
	case KindPayment:
		if sender == Treasury {
			return fmt.Errorf("%w: the treasury account can only issue deposits", ErrRule)
		}
		if b[sender] < p.AmountMinor {
			return fmt.Errorf("%w: balance %s, payment %s", ErrInsufficientFunds, FormatMinor(b[sender]), FormatMinor(p.AmountMinor))
		}
		b[sender] -= p.AmountMinor
	default:
		return fmt.Errorf("%w: unknown kind", ErrInvalidPayment)
	}
	if b[recipient] > math.MaxInt64-p.AmountMinor {
		return fmt.Errorf("%w: balance overflow", ErrRule)
	}
	b[recipient] += p.AmountMinor
	return nil
}

// Replay walks transactions in log order. Valid payments are applied; invalid
// or rule-breaking ones are skipped and reported, so a display can still show
// balances while verification reports the problem.
func Replay(txs []tx.Signed) (Balances, []error) {
	b := Balances{}
	var errs []error
	for i, s := range txs {
		p, structured, err := Parse(s.Tx.Payload)
		if !structured {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("transaction %s (log entry %d): %w", s.Tx.ID, i, err))
			continue
		}
		if err := b.Apply(s.Tx.Sender, s.Tx.Recipient, p); err != nil {
			errs = append(errs, fmt.Errorf("transaction %s (log entry %d): %w", s.Tx.ID, i, err))
		}
	}
	return b, errs
}
