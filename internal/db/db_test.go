package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpenMigratesAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	d, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	if err := d.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version < 1 {
		t.Fatalf("user_version = %d, %v", version, err)
	}
	var mode string
	if err := d.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, %v", mode, err)
	}
	var fk int
	if err := d.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, %v", fk, err)
	}
	if _, err := d.Exec(`INSERT INTO users (email, password_hash, created_at) VALUES ('a@example.com', 'x', 1)`); err != nil {
		t.Fatal(err)
	}
	d.Close()

	// Reopening runs Migrate again; nothing is re-applied and the data stays.
	d, err = OpenFile(ctx, filepath.Join(dir, "penqalam.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var n int
	if err := d.QueryRow("SELECT count(*) FROM users WHERE email = 'A@EXAMPLE.COM'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("users = %d, %v (email should match case-insensitively)", n, err)
	}
}

func TestCascadeDeletes(t *testing.T) {
	d, err := Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	mustExec := func(q string) {
		t.Helper()
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO users (id, email, password_hash, created_at) VALUES (1, 'a@example.com', 'x', 1)`)
	mustExec(`INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (x'01', 1, 1, 2)`)
	mustExec(`INSERT INTO email_tokens (token_hash, user_id, purpose, expires_at, created_at) VALUES (x'02', 1, 'verify', 2, 1)`)
	mustExec(`DELETE FROM users WHERE id = 1`)
	var n int
	d.QueryRow(`SELECT (SELECT count(*) FROM sessions) + (SELECT count(*) FROM email_tokens)`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d rows left after deleting the user", n)
	}
}
