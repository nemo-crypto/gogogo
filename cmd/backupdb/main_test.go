package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotDatabaseIncludesCommittedWAL(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	source := filepath.Join(dir, "source #1.db")
	target := filepath.Join(dir, "backup's copy.db")
	db, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, query := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA wal_autocheckpoint=0",
		"CREATE TABLE candles (id INTEGER PRIMARY KEY, close_price TEXT)",
		"INSERT INTO candles VALUES (1, '10.25')",
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	wal, err := os.Stat(source + "-wal")
	if err != nil {
		t.Fatal(err)
	}
	if wal.Size() == 0 {
		t.Fatal("fixture has no WAL data")
	}

	if err := snapshotDatabase(ctx, source, target); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE candles SET close_price = '11.50'"); err != nil {
		t.Fatal(err)
	}
	if err := snapshotDatabase(ctx, source, target); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected existing backup error, got %v", err)
	}

	copy, err := sql.Open("sqlite", target)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	var value string
	if err := copy.QueryRowContext(ctx, "SELECT close_price FROM candles WHERE id = 1").Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "10.25" {
		t.Fatalf("backup price = %q, want 10.25", value)
	}
	if files, err := filepath.Glob(filepath.Join(dir, ".sqlite-backup-*")); err != nil || len(files) != 0 {
		t.Fatalf("unexpected temporary backup files: %v (%v)", files, err)
	}
}

func TestSnapshotDatabaseDoesNotCreateMissingSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "missing.db")
	target := filepath.Join(dir, "backup.db")
	if err := snapshotDatabase(context.Background(), source, target); err == nil {
		t.Fatal("expected missing source error")
	}
	for _, path := range []string{source, target} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s to remain absent, got %v", path, err)
		}
	}
}
