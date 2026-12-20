package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"gogogo/internal/config"

	_ "modernc.org/sqlite"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	source := env("DATABASE_DSN", "data.db")
	backupDir := env("BACKUP_PATH", "./backups")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return fmt.Errorf("create backup dir: %w", err)
	}
	target := filepath.Join(backupDir, fmt.Sprintf("data-%s.db", time.Now().UTC().Format("20060102T150405Z")))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := snapshotDatabase(ctx, source, target); err != nil {
		return err
	}
	fmt.Printf("backup_created source=%s target=%s\n", source, target)
	return nil
}

func snapshotDatabase(ctx context.Context, source string, target string) error {
	sourcePath, err := filepath.Abs(source)
	if err != nil {
		return fmt.Errorf("resolve source database path: %w", err)
	}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(sourcePath), RawQuery: "mode=ro&_pragma=busy_timeout(30000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return fmt.Errorf("open source database: %w", err)
	}
	defer db.Close()

	draft, err := os.CreateTemp(filepath.Dir(target), ".sqlite-backup-*")
	if err != nil {
		return fmt.Errorf("create temporary backup: %w", err)
	}
	defer os.Remove(draft.Name())
	defer draft.Close()
	// SQLite 负责生成包含已提交 WAL 记录的一致性快照。
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", draft.Name()); err != nil {
		return fmt.Errorf("snapshot SQLite database: %w", err)
	}
	if err := draft.Sync(); err != nil {
		return fmt.Errorf("sync backup database: %w", err)
	}
	// 在目录中原子发布，且同名备份已存在时不会覆盖。
	if err := os.Link(draft.Name(), target); err != nil {
		return fmt.Errorf("publish backup: %w", err)
	}
	return nil
}

func env(key string, fallback string) string {
	return config.Env(key, fallback)
}
