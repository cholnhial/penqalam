// Package backup takes consistent snapshots of the SQLite database and keeps the newest few.
package backup

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	prefix = "penqalam-"
	suffix = ".db"
	stamp  = "20060102-150405"
)

// Run writes a snapshot of db to dir/penqalam-YYYYMMDD-HHMMSS.db and then deletes all but the
// newest keep snapshots. VACUUM INTO reads inside one transaction, so the copy is consistent
// while the server keeps running. It returns the new snapshot's path.
func Run(ctx context.Context, db *sql.DB, dir string, keep int, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("backup dir: %w", err)
	}
	final := filepath.Join(dir, prefix+now.UTC().Format(stamp)+suffix)
	tmp := final + ".partial"
	_ = os.Remove(tmp) // left by a crashed run; VACUUM INTO refuses to overwrite
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("snapshot: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := Prune(dir, keep); err != nil {
		return final, fmt.Errorf("prune: %w", err)
	}
	return final, nil
}

// List returns the snapshots in dir, oldest first.
func List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasPrefix(n, prefix) && strings.HasSuffix(n, suffix) {
			names = append(names, n)
		}
	}
	sort.Strings(names) // the timestamp format sorts by time
	return names, nil
}

// Prune deletes all but the newest keep snapshots in dir.
func Prune(dir string, keep int) error {
	names, err := List(dir)
	if err != nil {
		return err
	}
	for len(names) > keep {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}
