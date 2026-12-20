package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strings"
	"time"

	"gogogo/internal/config"
	"gogogo/internal/dashboard"
	"gogogo/internal/sqliteutil"
	"gogogo/internal/storage"

	_ "modernc.org/sqlite"
)

func main() {
	addr := env("HTTP_ADDR", "127.0.0.1:8081")
	dsn := env("DATABASE_DSN", "data.db")
	haltFile := env("HALT_FILE", ".runtime/halt")

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		log.Fatalf("open sqlite database: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("ping sqlite database: %v", err)
	}
	if err := sqliteutil.Configure(ctx, db); err != nil {
		log.Fatalf("configure sqlite database: %v", err)
	}
	if err := storage.InitSQLiteSchema(ctx, db); err != nil {
		log.Fatalf("init sqlite schema: %v", err)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           dashboard.NewServer(db, haltFile).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	displayAddr := addr
	if strings.HasPrefix(addr, ":") {
		displayAddr = "localhost" + addr
	}
	log.Printf("dashboard listening on http://%s", displayAddr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("dashboard stopped: %v", err)
	}
}

func env(key string, fallback string) string {
	return config.Env(key, fallback)
}
