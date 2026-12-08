// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package suite

import "testing"

func TestDefaultIsActiveAndPostQuantum(t *testing.T) {
	d := Default()
	if d.ID != NQ1 || d.Status != Active {
		t.Fatalf("unexpected default suite: %+v", d)
	}
	if err := CheckForNewData(d.ID); err != nil {
		t.Fatal(err)
	}
}

func TestClassicalOnlySuiteIsRefused(t *testing.T) {
	if err := CheckForNewData(NQ0); err == nil {
		t.Fatal("classical-only suite must not be usable for new data")
	}
}

func TestUnknownSuiteIsRefused(t *testing.T) {
	if _, err := Get("NQ-404"); err == nil {
		t.Fatal("unknown suite must return an error")
	}
	if err := CheckForNewData(""); err == nil {
		t.Fatal("empty suite ID must be refused")
	}
}

func TestAllIsSorted(t *testing.T) {
	all := All()
	for i := 1; i < len(all); i++ {
		if all[i-1].ID > all[i].ID {
			t.Fatal("All() is not sorted")
		}
	}
}
