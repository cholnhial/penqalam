package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/db"
)

func TestRunAndPrune(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	database, err := db.Open(ctx, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.ExecContext(ctx,
		`INSERT INTO users (email, password_hash, created_at) VALUES ('a@example.com', 'x', 1)`); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(dataDir, "backups")
	start := time.Date(2026, 12, 1, 3, 30, 0, 0, time.UTC)
	var last string
	for i := 0; i < 4; i++ {
		last, err = Run(ctx, database, dir, 3, start.Add(time.Duration(i)*24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
	}
	if filepath.Base(last) != "penqalam-20261204-033000.db" {
		t.Fatalf("last = %s", last)
	}
	names, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"penqalam-20261202-033000.db", "penqalam-20261203-033000.db", "penqalam-20261204-033000.db"}
	if len(names) != len(want) {
		t.Fatalf("names = %v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v", names)
		}
	}
	if fi, _ := os.Stat(last); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", fi.Mode())
	}

	// The snapshot is a working database with the data in it.
	snap, err := db.OpenFile(ctx, last)
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	var n int
	if err := snap.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("users = %d, %v", n, err)
	}
}

func TestPruneIgnoresOtherFiles(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"penqalam-20260101-000000.db", "penqalam-20260102-000000.db", "notes.txt", "penqalam-x.db.partial"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Prune(dir, 1); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(dir)
	var got []string
	for _, e := range left {
		got = append(got, e.Name())
	}
	if len(got) != 3 || got[0] != "notes.txt" || got[1] != "penqalam-20260102-000000.db" {
		t.Fatalf("left = %v", got)
	}
}
