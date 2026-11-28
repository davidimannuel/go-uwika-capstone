package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/nurasacorner/operasional/internal/app"
	"github.com/nurasacorner/operasional/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("application stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL wajib diisi")
	}
	db, e := sql.Open("pgx", url)
	if e != nil {
		return e
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(3)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, c := context.WithTimeout(context.Background(), 45*time.Second)
	defer c()
	if e = db.PingContext(ctx); e != nil {
		return fmt.Errorf("database: %w", e)
	}
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if command == "migrate" {
		return migrations.Run(ctx, db)
	}
	if command == "bootstrap" {
		return (&app.Store{DB: db}).Bootstrap(ctx, os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"))
	}
	if command == "seed-demo" {
		flags := flag.NewFlagSet("seed-demo", flag.ContinueOnError)
		tenantID := flags.Int64("tenant-id", 0, "ID UMKM tujuan")
		name := flags.String("confirm-name", "", "Nama UMKM tujuan, persis seperti saat didaftarkan")
		if e = flags.Parse(os.Args[2:]); e != nil {
			return e
		}
		if *tenantID <= 0 || *name == "" || flags.NArg() != 0 {
			return fmt.Errorf("gunakan seed-demo --tenant-id=ID --confirm-name=NAMA_UMKM")
		}
		return (&app.Store{DB: db}).SeedDemo(ctx, *tenantID, *name)
	}
	if command != "serve" {
		return fmt.Errorf("perintah tersedia: serve, migrate, bootstrap, seed-demo")
	}
	if os.Getenv("AUTO_MIGRATE") == "true" {
		if e = migrations.Run(ctx, db); e != nil {
			return e
		}
	}
	if os.Getenv("ADMIN_EMAIL") != "" {
		if e = (&app.Store{DB: db}).Bootstrap(ctx, os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD")); e != nil {
			return e
		}
	}
	a, e := app.New(db, os.Getenv("APP_ENV") == "production")
	if e != nil {
		return e
	}
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{Addr: addr, Handler: a.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan error, 1)
	go func() { slog.Info("listening", "address", addr); done <- srv.ListenAndServe() }()
	select {
	case e := <-done:
		if errors.Is(e, http.ErrServerClosed) {
			return nil
		}
		return e
	case <-stop.Done():
		shutdown, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		return srv.Shutdown(shutdown)
	}
}
