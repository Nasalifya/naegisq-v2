// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package web

import (
	"database/sql"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver"
)

// rawExec edits the database file directly, the way an attacker with file access would.
func rawExec(t *testing.T, path, q string) {
	t.Helper()
	db, err := sql.Open("sqlite3", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(q); err != nil {
		t.Fatal(err)
	}
}
