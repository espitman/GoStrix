package postgres

import (
	"context"
	"github.com/espitman/GoStrix/module/database"
	"github.com/jackc/pgx/v5/pgxpool"
	"net"
	"os"
	"testing"
	"time"
)

// This opt-in check only reads the existing local database. No migrations or fixtures.
func TestLocalReadOnly(t *testing.T) {
	dsn := os.Getenv("GOSTRIX_LOCAL_TEST_DSN")
	if dsn == "" {
		t.Skip("local project DSN not configured")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		t.Fatal("invalid local DSN")
	}
	host := cfg.ConnConfig.Host
	if !net.ParseIP(host).IsLoopback() || len(cfg.ConnConfig.Fallbacks) > 0 {
		t.Fatal("use a single numeric loopback address with sslmode=disable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal("connection failed")
	}
	defer p.Close()
	u := NewUnit(&Pool{p})
	if e = u.Within(ctx, database.Options{ReadOnly: true}, func(c context.Context, w *database.Work) error {
		tx, e := Bind(w)
		if e != nil {
			return e
		}
		var readonly bool
		if e = tx.QueryRow(c, "select current_setting('transaction_read_only')::boolean").Scan(&readonly); e != nil {
			return e
		}
		if !readonly {
			t.Fatal("read-only transaction expected")
		}
		return nil
	}); e != nil {
		t.Fatal("read-only transaction failed")
	}
}
