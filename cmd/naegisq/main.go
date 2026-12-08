// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// naegisq is a small demo CLI for stage 1 of the rebuild.
//
//	naegisq suites   list the cryptographic suites and their status
//	naegisq demo     run a full sign / verify / encrypt / attack walk-through
package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/nasalifya/naegisq/internal/hybrid"
	"github.com/nasalifya/naegisq/internal/identity"
	"github.com/nasalifya/naegisq/internal/provenance"
	"github.com/nasalifya/naegisq/internal/suite"
	"github.com/nasalifya/naegisq/internal/tx"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "about":
		fmt.Println(provenance.Banner())
		fmt.Println(provenance.Origin)
		fmt.Println("Contact:", provenance.Contact)
	case "suites":
		for _, s := range suite.All() {
			fmt.Printf("%-5s [%s]\n  KEM: %s\n  signature: %s\n  AEAD: %s\n  KDF: %s\n  %s\n\n",
				s.ID, s.Status, s.KEM, s.Signature, s.AEAD, s.KDF, s.Note)
		}
	case "demo":
		if err := demo(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	default:
		handled, err := runStage2(os.Args[1], os.Args[2:])
		if !handled {
			usage()
			os.Exit(2)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: naegisq suites | demo | about | init | user-add <id> | pay | deposit | balances | seed-demo | list | verify | checkpoint | serve | passwd [id] | receipt <id> | check-receipt <file>")
}

func step(n int, s string) { fmt.Printf("\n[%d] %s\n", n, s) }

func demo() error {
	fmt.Println(provenance.Banner())
	now := time.Now()
	nasa, err := identity.New("nasa")
	if err != nil {
		return err
	}
	lifya, err := identity.New("lifya")
	if err != nil {
		return err
	}
	fmt.Println("Suite in use:", suite.Default().ID, "-", suite.Default().KEM, "/", suite.Default().Signature)
	fmt.Println("nasa  fingerprint:", nasa.Public().Fingerprint())
	fmt.Println("lifya fingerprint:", lifya.Public().Fingerprint())

	step(1, "Nasa signs a transfer; the bank verifies it")
	t, _ := tx.New("nasa", "lifya", "Transfer 5000 ZMW to account 002", now)
	s, err := tx.Sign(nasa, t)
	if err != nil {
		return err
	}
	v := tx.NewVerifier(tx.DefaultPolicy())
	fmt.Printf("  signature size: %d bytes\n", len(s.Signature))
	fmt.Println("  verify:", result(v.Verify(nasa.Public(), s, now)))

	step(2, "Attacker replays the same transaction")
	fmt.Println("  verify:", result(v.Verify(nasa.Public(), s, now)))

	step(3, "Attacker changes the amount")
	forged := *s
	forged.Tx.Payload = "Transfer 500000 ZMW to account 666"
	fmt.Println("  verify:", result(tx.NewVerifier(tx.DefaultPolicy()).Verify(nasa.Public(), &forged, now)))

	step(4, "Attacker presents a recording from an hour ago")
	fmt.Println("  verify:", result(tx.NewVerifier(tx.DefaultPolicy()).Verify(nasa.Public(), s, now.Add(time.Hour))))

	step(5, "Nasa encrypts a message to Lifya (hybrid X25519 + ML-KEM-768)")
	env, err := hybrid.Seal(lifya.Public(), "nasa", []byte("Account 002 PIN reset approved"))
	if err != nil {
		return err
	}
	fmt.Printf("  envelope: ML-KEM ciphertext %d bytes, ciphertext %d bytes\n", len(env.KEMCiphertext), len(env.Ciphertext))
	pt, err := hybrid.Open(lifya, "nasa", env)
	fmt.Printf("  lifya opens it: %q (%s)\n", pt, result(err))

	step(6, "Someone else tries to open it, and someone downgrades the suite")
	eve, _ := identity.New("eve")
	_, err = hybrid.Open(eve, "nasa", env)
	fmt.Println("  eve opens it:", result(err))
	env.Suite = suite.NQ0
	_, err = hybrid.Open(lifya, "nasa", env)
	fmt.Println("  downgrade to classical-only:", result(err))
	return nil
}

func result(err error) string {
	if err == nil {
		return "ACCEPTED"
	}
	var s string
	switch {
	case errors.Is(err, tx.ErrReplay):
		s = "replay"
	case errors.Is(err, tx.ErrBadSignature):
		s = "bad signature"
	case errors.Is(err, tx.ErrStale):
		s = "timestamp outside window"
	default:
		s = err.Error()
	}
	return "REJECTED (" + s + ")"
}
